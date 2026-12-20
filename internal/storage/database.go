package storage

import (
	"database/sql"
	"log"
	"os"

	_ "github.com/lib/pq"
)

const OutboxSchema = `
CREATE TABLE IF NOT EXISTS outbox (
    order_id bigint PRIMARY KEY,
    body jsonb NOT NULL
);`

func Open(schema string) *sql.DB {
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	db.SetMaxOpenConns(20)
	if _, err := db.Exec(schema + OutboxSchema); err != nil {
		log.Fatal(err)
	}
	return db
}
