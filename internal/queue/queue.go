package queue

import (
	"database/sql"
	"errors"
	"log"
	"os"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

var ErrInvalidMessage = errors.New("invalid message")

func Start(db *sql.DB, incoming, outgoing string, handle func([]byte) error) {
	go connect(incoming, func(ch *amqp.Channel) error {
		return consume(ch, incoming, handle)
	})
	go connect(outgoing, func(ch *amqp.Channel) error {
		return publish(ch, outgoing, db)
	})
}

func connect(name string, run func(*amqp.Channel) error) {
	for {
		err := session(name, run)
		log.Printf("queue %s: %v", name, err)
		time.Sleep(time.Second)
	}
}

func session(name string, run func(*amqp.Channel) error) error {
	conn, err := amqp.Dial(os.Getenv("RABBITMQ_URL"))
	if err != nil {
		return err
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		return err
	}
	if _, err := ch.QueueDeclare(name, true, false, false, false, nil); err != nil {
		return err
	}
	return run(ch)
}

func consume(ch *amqp.Channel, name string, handle func([]byte) error) error {
	if err := ch.Qos(16, 0, false); err != nil {
		return err
	}
	messages, err := ch.Consume(name, "", false, false, false, false, nil)
	if err != nil {
		return err
	}
	for msg := range messages {
		err := handle(msg.Body)
		if errors.Is(err, ErrInvalidMessage) {
			log.Printf("queue %s: invalid message %q", name, msg.MessageId)
			if err := msg.Reject(false); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		if err := msg.Ack(false); err != nil {
			return err
		}
	}
	return amqp.ErrClosed
}
