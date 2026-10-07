package rabbitmq

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/infrastructure"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/processor"
	amqp "github.com/rabbitmq/amqp091-go"
)

type PriceConsumer struct {
	conn    *infrastructure.RabbitMQConn
	usecase *processor.IngestPriceUsecase
	queue   string
}

func NewPriceConsumer(conn *infrastructure.RabbitMQConn, uc *processor.IngestPriceUsecase, queue string) *PriceConsumer {
	return &PriceConsumer{conn: conn, usecase: uc, queue: queue}
}

// Start bắt đầu consume message từ queue, block cho tới khi context bị huỷ.
func (c *PriceConsumer) Start(ctx context.Context) error {
	msgs, err := c.conn.Channel.Consume(c.queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-msgs:
			if !ok {
				return nil
			}
			c.handleDelivery(ctx, d)
		}
	}
}

func (c *PriceConsumer) handleDelivery(ctx context.Context, d amqp.Delivery) {

	var dto PriceMessageDTO
	if err := json.Unmarshal(d.Body, &dto); err != nil {
		log.Printf("❌ Lỗi parse JSON, loại bỏ message: %v", err)
		d.Nack(false, false)
		return
	}

	recordedAt, err := time.Parse(time.RFC3339, dto.RecordedAt)
	if err != nil {
		log.Printf("❌ recorded_at sai định dạng cho symbol %s: %v", dto.Symbol, err)
		d.Nack(false, false)
		return
	}

	input := processor.IngestPriceInput{
		Symbol:     dto.Symbol,
		Price:      dto.Price,
		Volume:     dto.Volume,
		Source:     dto.Source,
		RecordedAt: recordedAt,
	}

	if err := c.usecase.Handle(ctx, input); err != nil {
		log.Printf("⚠️ Lỗi xử lý tick %s: %v", dto.Symbol, err)
		d.Nack(false, false)
		return
	}

	d.Ack(false)
	log.Printf("✅ Đã lưu tick %s: %.2f", dto.Symbol, dto.Price)
}
