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
	usecase *processor.SyncSymbolsUsecase
	queue   string
}

func NewSymbolConsumer(conn *infrastructure.RabbitMQConn, uc *processor.SyncSymbolsUsecase, queue string) *SymbolConsumer {
	return &SymbolConsumer{conn: conn, usecase: uc, queue: queue}
}

func (c *SymbolConsumer) Start(ctx context.Context) error {
	msgs, ch, ok := subscribe(ctx, c.conn, c.queue)
	if !ok {
		return nil
	}
	defer func() { ch.Close() }()

	for {
		select {
		case <-ctx.Done():
			log.Println("🛑 Dừng symbol consumer theo context")
			return nil

		case d, ok := <-msgs:
			if !ok {
				log.Println("⚠️ Channel message symbol đã đóng - chờ kết nối lại")
				ch.Close()
				if msgs, ch, ok = subscribe(ctx, c.conn, c.queue); !ok {
					return nil
				}
				continue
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

	items := make([]processor.SymbolItem, len(dto.Symbols))
	for i, s := range dto.Symbols {
		items[i] = processor.SymbolItem{
			Ticker: s.Ticker, Name: s.Name, AssetType: s.AssetType, Exchange: s.Exchange, Tracked: s.Tracked,
			VolumeRank: s.Rank,
		}
	}

	result, err := c.usecase.Handle(ctx, processor.SyncSymbolsInput{
		Source:    dto.Source,
		Complete:  dto.Complete,
		AssetType: dto.AssetType,
		Items:     items,
	})
	if err != nil {
		// Cả lô chạy trong 1 transaction nên lỗi là không ghi gì -> không được ack (trước đây ack bừa làm mất
		// cả danh sách khi DB lỗi). Lỗi DB requeue 1 lần, lỗi dữ liệu / lỗi lặp lại thì vào DLQ để xem xét.
		requeue := isTransient(err) && !d.Redelivered
		log.Printf("⚠️ Lỗi đồng bộ %d symbol %s/%s (requeue=%t): %v", len(items), dto.Source, dto.AssetType, requeue, err)
		d.Nack(false, requeue)
		return
	}

	log.Printf("✅ Đã đồng bộ %d symbol %s/%s (đầy đủ: %t) - ngừng theo dõi %d mã",
		result.Upserted, dto.Source, dto.AssetType, dto.Complete, result.Deactivated)
	d.Ack(false)
}
