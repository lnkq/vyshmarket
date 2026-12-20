package orders

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"vyshmarket/internal/pkg/testdata"
)

func TestOrderAndPaymentRequest(t *testing.T) {
	t.Parallel()

	db := testdata.Database(t, Schema)
	service := New(db)
	handler := service.Handler()
	body := strings.NewReader(`{"amount":2500,"description":"Кружка"}`)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/orders?user_id=student", body))
	if response.Code != http.StatusCreated || response.Header().Get("Location") != "/orders/1?user_id=student" {
		t.Fatalf("создание заказа: HTTP %d, %s", response.Code, response.Body)
	}
	var status, user string
	var amount int
	testdata.FetchTableRecords(t, db, `
		SELECT o.status, q.body->>'user_id', q.body->>'amount'
		FROM orders o JOIN outbox q ON o.id = q.order_id
		WHERE o.id = 1 AND q.body->>'order_id' = '1'`, &status, &user, &amount)
	if status != "NEW" || user != "student" || amount != 2500 {
		t.Fatalf("получены статус %s, пользователь %s, сумма %d", status, user, amount)
	}

	for _, result := range []string{"FINISHED", "FINISHED", "CANCELLED"} {
		if err := service.ApplyResult([]byte(`{"order_id":1,"status":"` + result + `"}`)); err != nil {
			t.Fatal(err)
		}
	}
	testdata.FetchTableRecords(t, db, "SELECT status FROM orders WHERE id = 1", &status)
	if status != "FINISHED" {
		t.Fatalf("повторный результат изменил статус заказа на %s", status)
	}
}

func TestOrderRollsBackWithoutPaymentRequest(t *testing.T) {
	t.Parallel()

	db := testdata.Database(t, Schema)
	testdata.SetupDatabaseRecords(t, db, "INSERT INTO outbox VALUES (1, '{}')")
	response := httptest.NewRecorder()
	body := strings.NewReader(`{"amount":2500,"description":"Кружка"}`)
	New(db).Handler().ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/orders?user_id=student", body))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("ожидалась ошибка записи outbox, получен HTTP %d", response.Code)
	}
	var count int
	testdata.FetchTableRecords(t, db, "SELECT count(*) FROM orders", &count)
	if count != 0 {
		t.Fatal("заказ сохранился без задачи на оплату")
	}
}
