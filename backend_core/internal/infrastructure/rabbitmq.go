package infrastructure

import (
	"fmt"
	"log"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/nguyentrongtuyen3101/backend_core/internal/config"
)

// RabbitMQConn gói lại connection + channel, để nơi khác chỉ cần Channel để consume.
type RabbitMQConn struct {
	Conn    *amqp.Connection
	Channel *amqp.Channel
}

// NewRabbitMQConn kết nối RabbitMQ và khai báo sẵn 2 queue để consume:
// 1 cho luồng giá (data-processor-queue, bind vào raw-prices)
// 1 cho luồng đồng bộ symbol (symbol-sync-queue, bind vào symbol-updates)
func NewRabbitMQConn(cfg *config.Config) (*RabbitMQConn, error) {
	conn, err := amqp.Dial(cfg.RabbitMQ.URL)
	if err != nil {
		return nil, fmt.Errorf("không kết nối được RabbitMQ: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("không mở được channel RabbitMQ: %w", err)
	}

	if err := ch.Qos(cfg.RabbitMQ.PrefetchCount, 0, false); err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("không set được QoS: %w", err)
	}

	// --- Queue cho luồng giá ---
	_, err = ch.QueueDeclare(
		cfg.RabbitMQ.Queue,
		true,  // durable
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		nil,
	)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("không declare được queue %s: %w", cfg.RabbitMQ.Queue, err)
	}

	err = ch.QueueBind(
		cfg.RabbitMQ.Queue,
		"", // routing key - bỏ qua với fanout
		cfg.RabbitMQ.Exchange,
		false,
		nil,
	)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("không bind được queue %s vào exchange %s: %w", cfg.RabbitMQ.Queue, cfg.RabbitMQ.Exchange, err)
	}

	// --- Queue cho luồng đồng bộ symbol ---
	_, err = ch.QueueDeclare(
		cfg.RabbitMQ.QueueSymbolSync,
		true,
		false,
		false,
		false,
		nil,
	)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("không declare được queue %s: %w", cfg.RabbitMQ.QueueSymbolSync, err)
	}

	err = ch.QueueBind(
		cfg.RabbitMQ.QueueSymbolSync,
		"",
		cfg.RabbitMQ.ExchangeSymbols,
		false,
		nil,
	)
	if err != nil {
		ch.Close()
		conn.Close()
		return nil, fmt.Errorf("không bind được queue %s vào exchange %s: %w", cfg.RabbitMQ.QueueSymbolSync, cfg.RabbitMQ.ExchangeSymbols, err)
	}

	log.Println("✅ Kết nối RabbitMQ thành công")
	return &RabbitMQConn{Conn: conn, Channel: ch}, nil
}

func (r *RabbitMQConn) Close() {
	if r.Channel != nil {
		r.Channel.Close()
	}
	if r.Conn != nil {
		r.Conn.Close()
	}
}
