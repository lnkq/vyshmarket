package gateway_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vyshmarket/internal/api"
	"vyshmarket/internal/gateway"
	"vyshmarket/internal/orders"
	"vyshmarket/internal/payments"
)

func TestInvalidRequests(t *testing.T) {
	t.Parallel()

	orderServer := httptest.NewServer(orders.New(nil).Handler())
	t.Cleanup(orderServer.Close)
	paymentServer := httptest.NewServer(payments.New(nil).Handler())
	t.Cleanup(paymentServer.Close)
	handler := gateway.New(orderServer.URL, paymentServer.URL)

	cases := []struct {
		name   string
		method string
		path   string
		body   string
		code   string
	}{
		{
			name:   "missing user",
			method: http.MethodGet,
			path:   "/accounts/balance",
			code:   "invalid_user",
		},
		{
			name:   "ambiguous user",
			method: http.MethodPost,
			path:   "/accounts?user_id=a&user_id=b",
			code:   "invalid_user",
		},
		{
			name:   "negative top-up",
			method: http.MethodPost,
			path:   "/accounts/top-up?user_id=a",
			body:   `{"amount":-10}`,
			code:   "invalid_amount",
		},
		{
			name:   "fractional kopecks",
			method: http.MethodPost,
			path:   "/orders?user_id=a",
			body:   `{"amount":1.5,"description":"Кружка"}`,
			code:   "invalid_body",
		},
		{
			name:   "zero price",
			method: http.MethodPost,
			path:   "/orders?user_id=a",
			body:   `{"amount":0,"description":"Кружка"}`,
			code:   "invalid_order",
		},
		{
			name:   "invalid order id",
			method: http.MethodGet,
			path:   "/orders/0?user_id=a",
			code:   "invalid_id",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			response := httptest.NewRecorder()
			handler.ServeHTTP(response, httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)))
			var problem api.Problem
			if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
				t.Fatal(err)
			}
			if response.Code != http.StatusBadRequest || problem.Code != tc.code || problem.Message == "" {
				t.Fatalf("HTTP %d, ошибка %+v, ожидалась %s", response.Code, problem, tc.code)
			}
		})
	}
}
