package orders

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"vyshmarket/internal/api"
	"vyshmarket/internal/queue"
)

const Schema = `
CREATE TABLE IF NOT EXISTS orders (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id text NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    description text NOT NULL,
    status text NOT NULL DEFAULT 'NEW' CHECK (status IN ('NEW', 'FINISHED', 'CANCELLED'))
);
CREATE INDEX IF NOT EXISTS orders_by_user ON orders (user_id, id);
`

type Orders struct {
	db *sql.DB
}

func New(db *sql.DB) *Orders {
	return &Orders{db: db}
}

func (s *Orders) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /orders", api.WithUser(s.create))
	mux.HandleFunc("GET /orders", api.WithUser(s.list))
	mux.HandleFunc("GET /orders/{id}", api.WithUser(s.get))
	return mux
}

func (s *Orders) create(w http.ResponseWriter, r *http.Request, user string) {
	var input struct {
		Amount      int64  `json:"amount"`
		Description string `json:"description"`
	}
	if !api.Decode(w, r, &input) {
		return
	}
	input.Description = strings.TrimSpace(input.Description)
	if input.Amount <= 0 || input.Description == "" || strings.ContainsRune(input.Description, 0) {
		api.Error(w, http.StatusBadRequest, "invalid_order", "Укажите положительную сумму в копейках и описание заказа.")
		return
	}

	order := api.Order{
		UserID:      user,
		Amount:      input.Amount,
		Description: input.Description,
	}
	if err := s.save(r.Context(), &order); err != nil {
		api.DatabaseError(w, err)
		return
	}
	w.Header().Set("Location", "/orders/"+strconv.FormatInt(order.ID, 10)+"?"+r.URL.Query().Encode())
	api.JSON(w, http.StatusCreated, order)
}

func (s *Orders) save(ctx context.Context, order *api.Order) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	err = tx.QueryRowContext(ctx, `
		INSERT INTO orders (user_id, amount, description)
		VALUES ($1, $2, $3) RETURNING id, status`,
		order.UserID, order.Amount, order.Description).Scan(&order.ID, &order.Status)
	if err != nil {
		return err
	}

	err = queue.Enqueue(tx, order.ID, api.PaymentRequest{
		OrderID: order.ID,
		UserID:  order.UserID,
		Amount:  order.Amount,
	})
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Orders) list(w http.ResponseWriter, r *http.Request, user string) {
	rows, err := s.db.QueryContext(r.Context(), `
		SELECT id, amount, description, status FROM orders
		WHERE user_id = $1 ORDER BY id DESC`, user)
	if err != nil {
		api.DatabaseError(w, err)
		return
	}
	defer rows.Close()

	orders := make([]api.Order, 0)
	for rows.Next() {
		order := api.Order{UserID: user}
		if err := rows.Scan(&order.ID, &order.Amount, &order.Description, &order.Status); err != nil {
			api.DatabaseError(w, err)
			return
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		api.DatabaseError(w, err)
		return
	}
	api.JSON(w, http.StatusOK, orders)
}

func (s *Orders) get(w http.ResponseWriter, r *http.Request, user string) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		api.Error(w, http.StatusBadRequest, "invalid_id", "Проверьте номер заказа.")
		return
	}

	order := api.Order{ID: id, UserID: user}
	err = s.db.QueryRowContext(r.Context(), `
		SELECT amount, description, status FROM orders
		WHERE id = $1 AND user_id = $2`, id, user).Scan(&order.Amount, &order.Description, &order.Status)
	if errors.Is(err, sql.ErrNoRows) {
		api.Error(w, http.StatusNotFound, "order_not_found", "Заказ не найден.")
		return
	}
	if err != nil {
		api.DatabaseError(w, err)
		return
	}
	api.JSON(w, http.StatusOK, order)
}

func (s *Orders) ApplyResult(body []byte) error {
	var result api.PaymentResult
	if json.Unmarshal(body, &result) != nil || result.OrderID <= 0 ||
		(result.Status != api.Finished && result.Status != api.Cancelled) {
		return queue.ErrInvalidMessage
	}
	_, err := s.db.Exec(`
		UPDATE orders SET status = $2
		WHERE id = $1 AND status = 'NEW'`, result.OrderID, result.Status)
	return err
}
