package gateway

import (
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"

	"vyshmarket/internal/api"
)

func New(ordersURL, paymentsURL string) http.Handler {
	orders := proxy(ordersURL)
	payments := proxy(paymentsURL)

	mux := http.NewServeMux()
	mux.Handle("POST /accounts", payments)
	mux.Handle("POST /accounts/top-up", payments)
	mux.Handle("GET /accounts/balance", payments)
	mux.Handle("POST /orders", orders)
	mux.Handle("GET /orders", orders)
	mux.Handle("GET /orders/{id}", orders)
	return mux
}

func proxy(address string) http.Handler {
	target, err := url.Parse(address)
	if err != nil {
		log.Fatal(err)
	}
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("gateway: %v", err)
		api.Error(w, http.StatusServiceUnavailable, "service_unavailable", "Сервис временно недоступен.")
	}
	return proxy
}
