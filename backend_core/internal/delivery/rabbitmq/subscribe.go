package rabbitmq

import (
	"context"
	"log"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/nguyentrongtuyen3101/backend_core/internal/infrastructure"
)

const resubscribeDelay = 2 * time.Second

// subscribe bắt đầu consume queue; đang mất kết nối RabbitMQ thì thử lại mỗi resubscribeDelay tới khi được
// (kết nối tự phục hồi trong RabbitMQConn). ok = false khi ctx huỷ trước lúc consume được.
func subscribe(ctx context.Context, conn *infrastructure.RabbitMQConn, queue string) (<-chan amqp.Delivery, *amqp.Channel, bool) {
	for {
		msgs, ch, err := conn.Consume(queue)
		if err == nil {
			log.Printf("👂 Bắt đầu consume queue: %s", queue)
			return msgs, ch, true
		}
		log.Printf("⚠️ Chưa consume được queue %s, thử lại sau %s: %v", queue, resubscribeDelay, err)
		select {
		case <-ctx.Done():
			return nil, nil, false
		case <-time.After(resubscribeDelay):
		}
	}
}
