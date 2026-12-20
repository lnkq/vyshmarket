package main

import (
	"vyshmarket/internal/api"
	"vyshmarket/internal/orders"
	"vyshmarket/internal/queue"
	"vyshmarket/internal/storage"
)

func main() {
	db := storage.Open(orders.Schema)
	service := orders.New(db)
	queue.Start(db, api.PaymentResults, api.PaymentRequests, service.ApplyResult)
	api.Serve(api.Env("ADDR", ":8081"), service.Handler())
}
