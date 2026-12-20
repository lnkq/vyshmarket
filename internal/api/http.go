package api

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func WithUser(handler func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ids := r.URL.Query()["user_id"]
		if len(ids) != 1 || !ValidUser(ids[0]) {
			Error(w, http.StatusBadRequest, "invalid_user", "Укажите один user_id длиной до 100 байт.")
			return
		}
		handler(w, r, ids[0])
	}
}

func ValidUser(id string) bool {
	return id != "" && len(id) <= 100 && utf8.ValidString(id) && strings.TrimSpace(id) == id && !strings.ContainsRune(id, 0)
}

func Decode(w http.ResponseWriter, r *http.Request, value any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(value) != nil || decoder.Decode(new(any)) != io.EOF {
		Error(w, http.StatusBadRequest, "invalid_body", "Проверьте формат JSON и поля запроса.")
		return false
	}
	return true
}

func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write HTTP response: %v", err)
	}
}

func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, Problem{Code: code, Message: message})
}

func DatabaseError(w http.ResponseWriter, err error) {
	log.Printf("database: %v", err)
	Error(w, http.StatusServiceUnavailable, "database_unavailable", "Не удалось выполнить операцию со счетом или заказом.")
}

func Env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func Serve(addr string, handler http.Handler) {
	server := http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	log.Printf("listening on %s", addr)
	log.Fatal(server.ListenAndServe())
}
