package api

const (
	PaymentRequests = "payment.requests"
	PaymentResults  = "payment.results"

	Finished  = "FINISHED"
	Cancelled = "CANCELLED"
)

type Order struct {
	ID          int64  `json:"id"`
	UserID      string `json:"user_id"`
	Amount      int64  `json:"amount"`
	Description string `json:"description"`
	Status      string `json:"status"`
}

type Account struct {
	UserID  string `json:"user_id"`
	Balance int64  `json:"balance"`
}

type PaymentRequest struct {
	OrderID int64  `json:"order_id"`
	UserID  string `json:"user_id"`
	Amount  int64  `json:"amount"`
}

type PaymentResult struct {
	OrderID int64  `json:"order_id"`
	Status  string `json:"status"`
}
