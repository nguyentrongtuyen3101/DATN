package infrastructure

import (
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/nguyentrongtuyen3101/backend_core/internal/config"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// RabbitMQConn giữ kết nối RabbitMQ và TỰ KẾT NỐI LẠI khi mất (RabbitMQ restart, mạng chập chờn, máy ngủ):
// trước đây mất kết nối 1 lần là consumer dừng hẳn, tick dồn trong queue tới khi restart backend.
// Mỗi consumer mở channel riêng qua Consume; khi channel đóng, consumer gọi lại Consume để nhận kết nối mới.
type RabbitMQConn struct {
	cfg    config.RabbitMQConfig
	mu     sync.RWMutex
	conn   *amqp.Connection
	closed atomic.Bool
}

const (
	reconnectMinDelay = time.Second
	reconnectMaxDelay = 30 * time.Second
)

// NewRabbitMQConn kết nối RabbitMQ và tự khai báo toàn bộ topology cần để consume,
// nên không phụ thuộc Data_Collector phải chạy trước:
//
//	raw-prices     (fanout) -> data-processor-queue -- Nack --> dlx -> data-processor-queue.dlq
//	symbol-updates (fanout) -> symbol-sync-queue    -- Nack --> dlx -> symbol-sync-queue.dlq
//
// Tham số exchange/queue PHẢI khớp với Data_Collector (src/publishers/rabbitmq.publisher.js),
// lệch 1 tham số là RabbitMQ trả PRECONDITION_FAILED và đóng channel.
func NewRabbitMQConn(cfg *config.Config) (*RabbitMQConn, error) {
	r := &RabbitMQConn{cfg: cfg.RabbitMQ}
	conn, err := r.dial()
	if err != nil {
		return nil, err
	}
	r.conn = conn
	go r.watch(conn)
	log.Println("✅ Kết nối RabbitMQ thành công")
	return r, nil
}

// dial mở kết nối mới và khai báo lại topology (queue durable vẫn còn, khai báo lại không mất message).
func (r *RabbitMQConn) dial() (*amqp.Connection, error) {
	conn, err := amqp.Dial(r.cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("không kết nối được RabbitMQ: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("không mở được channel RabbitMQ: %w", err)
	}
	defer ch.Close()
	if err := declareTopology(ch, r.cfg); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// watch chờ kết nối đóng rồi kết nối lại (lùi dần 1s -> 30s) cho tới khi được hoặc backend tắt.
func (r *RabbitMQConn) watch(conn *amqp.Connection) {
	reason := <-conn.NotifyClose(make(chan *amqp.Error, 1))
	if r.closed.Load() {
		return
	}
	log.Printf("⚠️ Mất kết nối RabbitMQ (%v) - đang kết nối lại", reason)
	delay := reconnectMinDelay
	for !r.closed.Load() {
		next, err := r.dial()
		if err == nil {
			r.mu.Lock()
			r.conn = next
			r.mu.Unlock()
			log.Println("✅ Đã kết nối lại RabbitMQ")
			go r.watch(next)
			return
		}
		log.Printf("⚠️ Kết nối lại RabbitMQ thất bại, thử lại sau %s: %v", delay, err)
		time.Sleep(delay)
		delay = min(delay*2, reconnectMaxDelay)
	}
}

func (r *RabbitMQConn) current() *amqp.Connection {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.conn
}

// Channel mở channel mới trên kết nối hiện tại (lỗi nếu đang mất kết nối).
func (r *RabbitMQConn) Channel() (*amqp.Channel, error) {
	return r.current().Channel()
}

// Consume mở channel riêng (đặt prefetch) và bắt đầu nhận message của queue. Channel đóng (mất kết nối)
// thì kênh message trả về cũng đóng -> người gọi đóng channel cũ rồi gọi lại Consume.
func (r *RabbitMQConn) Consume(queue string) (<-chan amqp.Delivery, *amqp.Channel, error) {
	ch, err := r.Channel()
	if err != nil {
		return nil, nil, err
	}
	if err := ch.Qos(r.cfg.PrefetchCount, 0, false); err != nil {
		ch.Close()
		return nil, nil, fmt.Errorf("không set được QoS: %w", err)
	}
	msgs, err := ch.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		ch.Close()
		return nil, nil, err
	}
	return msgs, ch, nil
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

// Close đóng kết nối và tắt tự kết nối lại (gọi khi backend dừng).
func (r *RabbitMQConn) Close() {
	r.closed.Store(true)
	r.current().Close()
}

// QueueStats hỏi số message chờ / consumer của từng queue. Mỗi queue dùng 1 channel riêng: hỏi queue chưa
// tồn tại làm RabbitMQ đóng channel đó, không ảnh hưởng channel đang consume.
func (r *RabbitMQConn) QueueStats(names []string) []domain.QueueStatus {
	out := make([]domain.QueueStatus, 0, len(names))
	for _, name := range names {
		status := domain.QueueStatus{Name: name}
		ch, err := r.Channel()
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
