package payments

import (
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"time"

	"vyshmarket/internal/api"
	"vyshmarket/internal/queue"
)

func (s *Payments) Receive(body []byte) error {
	var request api.PaymentRequest
	if json.Unmarshal(body, &request) != nil || request.OrderID <= 0 ||
		!api.ValidUser(request.UserID) || request.Amount <= 0 {
		return queue.ErrInvalidMessage
	}

	_, err := s.db.Exec(`
		INSERT INTO inbox (order_id, user_id, amount) VALUES ($1, $2, $3)
		ON CONFLICT (order_id) DO NOTHING`, request.OrderID, request.UserID, request.Amount)
	return err
}

func (s *Payments) ProcessInbox() {
	for {
		err := s.processNext()
		if errors.Is(err, sql.ErrNoRows) {
			time.Sleep(100 * time.Millisecond)
		} else if err != nil {
			log.Printf("payment: %v", err)
			time.Sleep(time.Second)
		}
	}
}

func (s *Payments) processNext() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var request api.PaymentRequest
	err = tx.QueryRow(`
		SELECT order_id, user_id, amount FROM inbox
		WHERE status IS NULL
		ORDER BY order_id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&request.OrderID, &request.UserID, &request.Amount)
	if err != nil {
		return err
	}

	debit, err := tx.Exec(`
		UPDATE accounts SET balance = balance - $2
		WHERE user_id = $1 AND balance >= $2`, request.UserID, request.Amount)
	if err != nil {
		return err
	}
	rows, err := debit.RowsAffected()
	if err != nil {
		return err
	}

	result := api.PaymentResult{
		OrderID: request.OrderID,
		Status:  api.Cancelled,
	}
	if rows == 1 {
		result.Status = api.Finished
	}

	if _, err := tx.Exec("UPDATE inbox SET status = $2 WHERE order_id = $1", result.OrderID, result.Status); err != nil {
		return err
	}
	if err := queue.Enqueue(tx, result.OrderID, result); err != nil {
		return err
	}
	return tx.Commit()
}
