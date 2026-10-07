package rabbitmq

import (
	"context"
	"encoding/json"
	"log"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/nguyentrongtuyen3101/backend_core/internal/infrastructure"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/processor"
)

type SymbolConsumer struct {
	conn    *infrastructure.RabbitMQConn
	usecase *processor.UpsertSymbolUsecase
	queue   string
}

func NewSymbolConsumer(conn *infrastructure.RabbitMQConn, uc *processor.UpsertSymbolUsecase, queue string) *SymbolConsumer {
	return &SymbolConsumer{conn: conn, usecase: uc, queue: queue}
}

func (c *SymbolConsumer) Start(ctx context.Context) error {
	msgs, err := c.conn.Channel.Consume(c.queue, "", false, false, false, false, nil)
	if err != nil {
		return err
	}

	log.Printf("👂 Bắt đầu consume queue: %s", c.queue)

	for {
		select {
		case <-ctx.Done():
			log.Println("🛑 Dừng symbol consumer theo context")
			return nil

		case d, ok := <-msgs:
			if !ok {
				log.Println("⚠️ Channel message đã đóng")
				return nil
			}
			c.handleDelivery(ctx, d)
		}
	}
}

func (c *SymbolConsumer) handleDelivery(ctx context.Context, d amqp.Delivery) {
	var dto SymbolListMessageDTO
	if err := json.Unmarshal(d.Body, &dto); err != nil {
		log.Printf("❌ Lỗi parse JSON symbol list, loại bỏ message: %v", err)
		d.Nack(false, false)
		return
	}

	successCount := 0
	for _, item := range dto.Symbols {
		input := processor.UpsertSymbolInput{
			Ticker:    item.Ticker,
			Name:      item.Name,
			AssetType: item.AssetType,
			Exchange:  item.Exchange,
		}

		if err := c.usecase.Handle(ctx, input); err != nil {
			log.Printf("⚠️ Lỗi upsert symbol %s: %v", item.Ticker, err)
			continue // 1 symbol lỗi không nên làm rớt cả batch
		}
		successCount++
	}

	log.Printf("✅ Đã đồng bộ %d/%d symbol (nguồn: %s)", successCount, len(dto.Symbols), dto.Source)
	d.Ack(false)
}
