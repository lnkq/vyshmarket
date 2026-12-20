package payments

import (
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vyshmarket/internal/pkg/testdata"
)

func TestPaymentRedelivery(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		balance   int
		status    string
		remaining int
	}{
		{name: "exact balance", balance: 100, status: "FINISHED", remaining: 0},
		{name: "enough for two payments", balance: 300, status: "FINISHED", remaining: 200},
		{name: "insufficient funds", balance: 99, status: "CANCELLED", remaining: 99},
		{name: "missing account", balance: -1, status: "CANCELLED", remaining: -1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			db := testdata.Database(t, Schema)
			service := New(db)
			if tc.balance >= 0 {
				testdata.SetupDatabaseRecords(t, db, "INSERT INTO accounts VALUES ('student', $1)", tc.balance)
			}
			message := []byte(`{"order_id":17,"user_id":"student","amount":100}`)
			for range 2 {
				if err := service.Receive(message); err != nil {
					t.Fatal(err)
				}
			}
			if err := service.processNext(); err != nil {
				t.Fatal(err)
			}

			var balance int
			var status string
			testdata.FetchTableRecords(t, db, `
				SELECT COALESCE((SELECT balance FROM accounts WHERE user_id = 'student'), -1), body->>'status'
				FROM outbox WHERE order_id = 17 AND body->>'order_id' = '17'`, &balance, &status)
			if balance != tc.remaining || status != tc.status {
				t.Fatalf("остаток %d, статус %s, ожидались %d и %s", balance, status, tc.remaining, tc.status)
			}

			testdata.SetupDatabaseRecords(t, db, "DELETE FROM outbox WHERE order_id = 17")
			if err := service.Receive(message); err != nil {
				t.Fatal(err)
			}
			if err := service.processNext(); !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("повторная обработка заказа: %v", err)
			}
		})
	}
}

func TestDebitRollsBackWithoutResult(t *testing.T) {
	t.Parallel()

	db := testdata.Database(t, Schema)
	service := New(db)
	testdata.SetupDatabaseRecords(t, db, `
		INSERT INTO accounts VALUES ('student', 300);
		INSERT INTO outbox VALUES (17, '{}');`)
	if err := service.Receive([]byte(`{"order_id":17,"user_id":"student","amount":100}`)); err != nil {
		t.Fatal(err)
	}
	if err := service.processNext(); err == nil {
		t.Fatal("ожидался конфликт ключа outbox")
	}

	var balance int
	var pending bool
	testdata.FetchTableRecords(t, db, `
		SELECT balance, status IS NULL FROM accounts JOIN inbox USING (user_id)
		WHERE order_id = 17`, &balance, &pending)
	if balance != 300 || !pending {
		t.Fatalf("после отката остаток %d, платеж ожидает обработки: %t", balance, pending)
	}
	testdata.SetupDatabaseRecords(t, db, "DELETE FROM outbox WHERE order_id = 17")
	if err := service.processNext(); err != nil {
		t.Fatal(err)
	}
	testdata.FetchTableRecords(t, db, "SELECT balance FROM accounts WHERE user_id = 'student'", &balance)
	if balance != 200 {
		t.Fatalf("остаток после повтора %d вместо 200", balance)
	}
}

func TestConcurrentPaymentsAndTopUps(t *testing.T) {
	t.Parallel()

	db := testdata.Database(t, Schema)
	service := New(db)
	handler := service.Handler()
	testdata.SetupDatabaseRecords(t, db, "INSERT INTO accounts VALUES ('student', 500)")
	const count = 12
	for id := 1; id <= count; id++ {
		message := fmt.Sprintf(`{"order_id":%d,"user_id":"student","amount":100}`, id)
		if err := service.Receive([]byte(message)); err != nil {
			t.Fatal(err)
		}
	}

	start := make(chan struct{})
	results := make(chan error, 2*count)
	for range count {
		go func() {
			<-start
			results <- service.processNext()
		}()
		go func() {
			<-start
			response := httptest.NewRecorder()
			request := httptest.NewRequest(http.MethodPost, "/accounts/top-up?user_id=student", strings.NewReader(`{"amount":5}`))
			handler.ServeHTTP(response, request)
			if response.Code != http.StatusOK {
				results <- fmt.Errorf("пополнение: HTTP %d, %s", response.Code, response.Body)
				return
			}
			results <- nil
		}()
	}
	close(start)
	for range 2 * count {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}

	var balance, finished, cancelled int
	testdata.FetchTableRecords(t, db, `
		SELECT (SELECT balance FROM accounts WHERE user_id = 'student'),
		       count(*) FILTER (WHERE status = 'FINISHED'),
		       count(*) FILTER (WHERE status = 'CANCELLED')
		FROM inbox`, &balance, &finished, &cancelled)
	if balance != 60 || finished != 5 || cancelled != 7 {
		t.Fatalf("остаток %d, оплачено %d, отменено %d", balance, finished, cancelled)
	}
}
