package main

import (
	"vyshmarket/internal/api"
	"vyshmarket/internal/payments"
	"vyshmarket/internal/queue"
	"vyshmarket/internal/storage"
)

func main() {
	db := storage.Open(payments.Schema)
	service := payments.New(db)
	queue.Start(db, api.PaymentRequests, api.PaymentResults, service.Receive)
	go service.ProcessInbox()
	api.Serve(api.Env("ADDR", ":8082"), service.Handler())
}
