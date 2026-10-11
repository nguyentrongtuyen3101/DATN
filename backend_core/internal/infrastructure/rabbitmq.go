package infrastructure

import (
	"fmt"
	"log"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/nguyentrongtuyen3101/backend_core/internal/config"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// RabbitMQConn gói lại connection + channel, để nơi khác chỉ cần Channel để consume.
type RabbitMQConn struct {
	Conn    *amqp.Connection
	Channel *amqp.Channel
}

// NewRabbitMQConn kết nối RabbitMQ và tự khai báo toàn bộ topology cần để consume,
// nên không phụ thuộc Data_Collector phải chạy trước:
//
//	raw-prices     (fanout) -> data-processor-queue -- Nack --> dlx -> data-processor-queue.dlq
//	symbol-updates (fanout) -> symbol-sync-queue    -- Nack --> dlx -> symbol-sync-queue.dlq
//
// Tham số exchange/queue PHẢI khớp với Data_Collector (src/publishers/rabbitmq.publisher.js),
// lệch 1 tham số là RabbitMQ trả PRECONDITION_FAILED và đóng channel.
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

	r := &RabbitMQConn{Conn: conn, Channel: ch}

	if err := ch.Qos(cfg.RabbitMQ.PrefetchCount, 0, false); err != nil {
		r.Close()
		return nil, fmt.Errorf("không set được QoS: %w", err)
	}

	if err := declareTopology(ch, cfg.RabbitMQ); err != nil {
		r.Close()
		return nil, err
	}

	log.Println("✅ Kết nối RabbitMQ thành công")
	return r, nil
}

func declareTopology(ch *amqp.Channel, rc config.RabbitMQConfig) error {
	exchanges := []struct{ name, kind string }{
		{rc.Exchange, rc.ExchangeType},
		{rc.ExchangeSymbols, rc.ExchangeType},
		{rc.DLX, amqp.ExchangeDirect},
	}
	for _, ex := range exchanges {
		// durable=true, autoDelete=false, internal=false, noWait=false
		if err := ch.ExchangeDeclare(ex.name, ex.kind, true, false, false, false, nil); err != nil {
			return fmt.Errorf("không declare được exchange %s: %w", ex.name, err)
		}
	}

	bindings := []struct{ queue, exchange string }{
		{rc.Queue, rc.Exchange},
		{rc.QueueSymbolSync, rc.ExchangeSymbols},
	}
	for _, b := range bindings {
		if err := declareQueueWithDLQ(ch, b.queue, b.exchange, rc.DLX); err != nil {
			return err
		}
	}
	return nil
}

// declareQueueWithDLQ khai báo queue chính (bind vào exchange) kèm DLQ riêng <queue>.dlq.
// Message bị Nack(requeue=false) ở queue chính sẽ được RabbitMQ chuyển sang dlx với
// routing key = tên queue, rồi vào đúng <queue>.dlq để review thủ công.
func declareQueueWithDLQ(ch *amqp.Channel, queue, exchange, dlx string) error {
	dlq := queue + ".dlq"

	if _, err := ch.QueueDeclare(dlq, true, false, false, false, nil); err != nil {
		return fmt.Errorf("không declare được queue %s: %w", dlq, err)
	}
	if err := ch.QueueBind(dlq, queue, dlx, false, nil); err != nil {
		return fmt.Errorf("không bind được queue %s vào exchange %s: %w", dlq, dlx, err)
	}

	args := amqp.Table{
		"x-dead-letter-exchange":    dlx,
		"x-dead-letter-routing-key": queue,
	}
	// durable=true, autoDelete=false, exclusive=false, noWait=false
	if _, err := ch.QueueDeclare(queue, true, false, false, false, args); err != nil {
		return fmt.Errorf("không declare được queue %s (nếu lỗi PRECONDITION_FAILED: xoá queue cũ khai báo thiếu DLX rồi chạy lại): %w", queue, err)
	}
	// routing key bỏ qua với fanout
	if err := ch.QueueBind(queue, "", exchange, false, nil); err != nil {
		return fmt.Errorf("không bind được queue %s vào exchange %s: %w", queue, exchange, err)
	}
	return nil
}

func (r *RabbitMQConn) Close() {
	if r.Channel != nil {
		r.Channel.Close()
	}
	if r.Conn != nil {
		r.Conn.Close()
	}
}

// QueueStats hỏi số message chờ / consumer của từng queue. Mỗi queue dùng 1 channel riêng: hỏi queue chưa
// tồn tại làm RabbitMQ đóng channel đó, không ảnh hưởng channel đang consume.
func (r *RabbitMQConn) QueueStats(names []string) []domain.QueueStatus {
	out := make([]domain.QueueStatus, 0, len(names))
	for _, name := range names {
		status := domain.QueueStatus{Name: name}
		ch, err := r.Conn.Channel()
		if err != nil {
			status.Error = err.Error()
			out = append(out, status)
			continue
		}
		q, err := ch.QueueDeclarePassive(name, true, false, false, false, nil)
		if err != nil {
			status.Error = err.Error()
		} else {
			status.Messages, status.Consumers = q.Messages, q.Consumers
			ch.Close()
		}
		out = append(out, status)
	}
	return out
}
