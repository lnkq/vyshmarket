package queue

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

func Enqueue(tx *sql.Tx, orderID int64, message any) error {
	body, err := json.Marshal(message)
	if err != nil {
		return err
	}
	_, err = tx.Exec("INSERT INTO outbox (order_id, body) VALUES ($1, $2)", orderID, string(body))
	return err
}

func publish(ch *amqp.Channel, name string, db *sql.DB) error {
	if err := ch.Confirm(false); err != nil {
		return err
	}
	returned := ch.NotifyReturn(make(chan amqp.Return, 1))
	for !ch.IsClosed() {
		err := publishNext(db, ch, name, returned)
		if errors.Is(err, sql.ErrNoRows) {
			time.Sleep(100 * time.Millisecond)
			continue
		}
		if err != nil {
			return err
		}
	}
	return amqp.ErrClosed
}

func publishNext(db *sql.DB, ch *amqp.Channel, name string, returned <-chan amqp.Return) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var orderID int64
	var body []byte
	err = tx.QueryRow(`
		SELECT order_id, body FROM outbox
		ORDER BY order_id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&orderID, &body)
	if err != nil {
		return err
	}

	confirmation, err := ch.PublishWithDeferredConfirm("", name, true, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		MessageId:    strconv.FormatInt(orderID, 10),
		Body:         body,
	})
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	accepted, err := confirmation.WaitContext(ctx)
	if err != nil {
		return err
	}
	if !accepted {
		return errors.New("message not confirmed")
	}
	select {
	case msg := <-returned:
		return fmt.Errorf("message returned: %s", msg.ReplyText)
	default:
	}

	if _, err := tx.Exec("DELETE FROM outbox WHERE order_id = $1", orderID); err != nil {
		return err
	}
	return tx.Commit()
}
