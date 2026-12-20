package payments

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/lib/pq"

	"vyshmarket/internal/api"
)

const Schema = `
CREATE TABLE IF NOT EXISTS accounts (
    user_id text PRIMARY KEY,
    balance bigint NOT NULL DEFAULT 0 CHECK (balance >= 0)
);
CREATE TABLE IF NOT EXISTS inbox (
    order_id bigint PRIMARY KEY,
    user_id text NOT NULL,
    amount bigint NOT NULL CHECK (amount > 0),
    status text CHECK (status IN ('FINISHED', 'CANCELLED'))
);
CREATE INDEX IF NOT EXISTS pending_payments ON inbox (order_id) WHERE status IS NULL;
`

type Payments struct {
	db *sql.DB
}

func New(db *sql.DB) *Payments {
	return &Payments{db: db}
}

func (s *Payments) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /accounts", api.WithUser(s.create))
	mux.HandleFunc("POST /accounts/top-up", api.WithUser(s.topUp))
	mux.HandleFunc("GET /accounts/balance", api.WithUser(s.balance))
	return mux
}

func (s *Payments) create(w http.ResponseWriter, r *http.Request, user string) {
	account := api.Account{UserID: user}
	err := s.db.QueryRowContext(r.Context(), `
		INSERT INTO accounts (user_id) VALUES ($1)
		ON CONFLICT DO NOTHING RETURNING balance`, user).Scan(&account.Balance)
	if errors.Is(err, sql.ErrNoRows) {
		api.Error(w, http.StatusConflict, "account_exists", "У пользователя уже есть счет.")
		return
	}
	if err != nil {
		api.DatabaseError(w, err)
		return
	}
	api.JSON(w, http.StatusCreated, account)
}

func (s *Payments) topUp(w http.ResponseWriter, r *http.Request, user string) {
	var input struct {
		Amount int64 `json:"amount"`
	}
	if !api.Decode(w, r, &input) {
		return
	}
	if input.Amount <= 0 {
		api.Error(w, http.StatusBadRequest, "invalid_amount", "Укажите положительную сумму в копейках.")
		return
	}

	row := s.db.QueryRowContext(r.Context(), `
		UPDATE accounts SET balance = balance + $2
		WHERE user_id = $1 RETURNING balance`, user, input.Amount)
	writeBalance(w, user, row)
}

func (s *Payments) balance(w http.ResponseWriter, r *http.Request, user string) {
	row := s.db.QueryRowContext(r.Context(), "SELECT balance FROM accounts WHERE user_id = $1", user)
	writeBalance(w, user, row)
}

func writeBalance(w http.ResponseWriter, user string, row *sql.Row) {
	account := api.Account{UserID: user}
	err := row.Scan(&account.Balance)
	var pgErr *pq.Error
	switch {
	case errors.Is(err, sql.ErrNoRows):
		api.Error(w, http.StatusNotFound, "account_not_found", "Счет не найден.")
	case errors.As(err, &pgErr) && pgErr.Code.Name() == "numeric_value_out_of_range":
		api.Error(w, http.StatusBadRequest, "balance_overflow", "Сумма превышает допустимый остаток.")
	case err != nil:
		api.DatabaseError(w, err)
	default:
		api.JSON(w, http.StatusOK, account)
	}
}
