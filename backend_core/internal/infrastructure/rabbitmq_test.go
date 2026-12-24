package infrastructure

import (
	"fmt"
	"os"
	"testing"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Integration test - cần RabbitMQ đang chạy, ví dụ:
//
//	TEST_RABBITMQ_URL="amqp://user:pass@localhost:25672/" go test ./internal/infrastructure/ -run Redrive
//
// Test tự tạo queue tạm (tên riêng) và xoá khi kết thúc, không đụng queue thật.
func TestRedrive_MovesBackAndKeepsExhausted(t *testing.T) {
	url := os.Getenv("TEST_RABBITMQ_URL")
	if url == "" {
		t.Skip("chưa đặt TEST_RABBITMQ_URL")
	}
	conn, err := amqp.Dial(url)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r := &RabbitMQConn{conn: conn}

	queue := fmt.Sprintf("test-redrive-%d", time.Now().UnixNano())
	ch, err := conn.Channel()
	if err != nil {
		t.Fatal(err)
	}
	defer ch.Close()
	for _, q := range []string{queue, queue + ".dlq"} {
		if _, err := ch.QueueDeclare(q, false, true, false, false, nil); err != nil {
			t.Fatal(err)
		}
		defer ch.QueueDelete(q, false, false, false)
	}
	// 3 message mới vào DLQ + 1 message đã được đẩy lại đủ 3 lần
	for i, count := range []any{nil, nil, nil, int32(3)} {
		headers := amqp.Table{}
		if count != nil {
			headers[redriveCountHeader] = count
		}
		body := []byte(fmt.Sprintf(`{"n":%d}`, i))
		if err := ch.Publish("", queue+".dlq", false, false, amqp.Publishing{Headers: headers, Body: body}); err != nil {
			t.Fatal(err)
		}
	}

	res, err := r.Redrive(queue, 3, 100)
	if err != nil {
		t.Fatal(err)
	}
	if res.Moved != 3 || res.Kept != 1 {
		t.Fatalf("Moved=%d Kept=%d, muốn 3 / 1", res.Moved, res.Kept)
	}

	main, err := ch.QueueDeclarePassive(queue, false, true, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	dlq, err := ch.QueueDeclarePassive(queue+".dlq", false, true, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if main.Messages != 3 || dlq.Messages != 1 {
		t.Fatalf("queue chính %d, DLQ %d message, muốn 3 / 1", main.Messages, dlq.Messages)
	}
	d, ok, err := ch.Get(queue, true)
	if err != nil || !ok {
		t.Fatalf("không đọc được message đã đẩy lại: %v", err)
	}
	if got := redriveCount(d.Headers); got != 1 {
		t.Errorf("x-redrive-count = %d, muốn 1", got)
	}
}
