package main

import (
	"vyshmarket/internal/api"
	"vyshmarket/internal/gateway"
)

func main() {
	handler := gateway.New(api.Env("ORDERS_URL", "http://orders:8081"), api.Env("PAYMENTS_URL", "http://payments:8082"))
	api.Serve(api.Env("ADDR", ":8080"), handler)
}
