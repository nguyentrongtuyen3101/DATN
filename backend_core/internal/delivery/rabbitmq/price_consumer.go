package rabbitmq

import (
	"context"
	"encoding/json"
	"errors"
	"hash/fnv"
	"log"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/infrastructure"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/processor"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	statsInterval = time.Minute
	workerBuffer  = 64
)

// Lỗi hạ tầng (DB restart / chập chờn) thử lại tại chỗ, giãn dần, tối đa transientGiveUp rồi mới vào DLQ.
// Trước đây chỉ requeue 1 lần: DB trục trặc vài giây là tick vào DLQ nằm mãi (23 tick ngày 9/12/2026).
// Worker đứng chờ thì các tick sau ở lại queue (prefetch) - không mất, xử lý tiếp khi DB lên.
var transientRetry = retryPolicy{min: 500 * time.Millisecond, max: 30 * time.Second, giveUp: 5 * time.Minute}

type retryPolicy struct{ min, max, giveUp time.Duration }

// retryTransient gọi fn tới khi thành công, gặp lỗi không phải hạ tầng, quá p.giveUp, hoặc ctx bị huỷ.
func retryTransient(ctx context.Context, p retryPolicy, transient func(error) bool, fn func() error) error {
	started := time.Now()
	delay := p.min
	for {
		err := fn()
		if err == nil || !transient(err) || time.Since(started) >= p.giveUp {
			return err
		}
		select {
		case <-ctx.Done():
			return err
		case <-time.After(delay):
		}
		delay = min(delay*2, p.max)
	}
}

type priceJob struct {
	delivery amqp.Delivery
	input    processor.IngestPriceInput
}

// priceStats đếm trong 1 khoảng statsInterval, ghi 1 dòng log thay cho log từng tick (vài trăm tick / giây
// giờ cao điểm - log từng dòng tự nó đã làm chậm consumer).
type priceStats struct {
	processed, failed atomic.Int64
	busyNanos         atomic.Int64
}

type PriceConsumer struct {
	conn    *infrastructure.RabbitMQConn
	usecase *processor.IngestPriceUsecase
	queue   string
	workers int
	stats   priceStats
}

// NewPriceConsumer: workers = số goroutine ghi DB song song. Tick được chia theo mã (cùng mã luôn vào cùng
// worker) nên mỗi mã vẫn xử lý đúng thứ tự - 2 bản cập nhật của cùng 1 nến không bị ghi ngược.
func NewPriceConsumer(conn *infrastructure.RabbitMQConn, uc *processor.IngestPriceUsecase, queue string, workers int) *PriceConsumer {
	if workers < 1 {
		workers = 1
	}
	return &PriceConsumer{conn: conn, usecase: uc, queue: queue, workers: workers}
}

// shardOf: worker của 1 mã (cố định theo tên mã).
func shardOf(symbol string, workers int) int {
	h := fnv.New32a()
	h.Write([]byte(symbol))
	return int(h.Sum32() % uint32(workers))
}

// Start bắt đầu consume message từ queue, block cho tới khi context bị huỷ (đợi các worker xử lý xong tick
// đang cầm rồi mới trả về).
func (c *PriceConsumer) Start(ctx context.Context) error {
	msgs, ch, ok := subscribe(ctx, c.conn, c.queue)
	if !ok {
		return nil
	}
	// Đóng channel SAU khi các worker xử lý xong (defer chạy ngược thứ tự) để ack được tick đang cầm
	defer func() { ch.Close() }()

	jobs := make([]chan priceJob, c.workers)
	var wg sync.WaitGroup
	for i := range jobs {
		jobs[i] = make(chan priceJob, workerBuffer)
		wg.Add(1)
		go func(in <-chan priceJob) {
			defer wg.Done()
			for job := range in {
				c.process(ctx, job)
			}
		}(jobs[i])
	}
	defer func() {
		for _, ch := range jobs {
			close(ch)
		}
		wg.Wait()
	}()

	ticker := time.NewTicker(statsInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			c.logStats()
		case d, ok := <-msgs:
			if !ok {
				// Mất kết nối RabbitMQ: tick chưa ack sẽ được RabbitMQ giao lại -> mở consume lại khi có kết nối
				log.Println("⚠️ Channel message giá đã đóng - chờ kết nối lại")
				ch.Close()
				if msgs, ch, ok = subscribe(ctx, c.conn, c.queue); !ok {
					return nil
				}
				continue
			}
			input, ok := decodePrice(d)
			if !ok {
				continue
			}
			jobs[shardOf(input.Symbol, c.workers)] <- priceJob{delivery: d, input: input}
		}
	}
}

// decodePrice đọc message; sai định dạng thì Nack (vào DLQ) và trả về false.
func decodePrice(d amqp.Delivery) (processor.IngestPriceInput, bool) {
	var dto PriceMessageDTO
	if err := json.Unmarshal(d.Body, &dto); err != nil {
		log.Printf("❌ Lỗi parse JSON, loại bỏ message: %v", err)
		d.Nack(false, false)
		return processor.IngestPriceInput{}, false
	}

	recordedAt, err := time.Parse(time.RFC3339, dto.RecordedAt)
	if err != nil {
		log.Printf("❌ recorded_at sai định dạng cho symbol %s: %v", dto.Symbol, err)
		d.Nack(false, false)
		return processor.IngestPriceInput{}, false
	}

	return processor.IngestPriceInput{
		Symbol:     dto.Symbol,
		Price:      dto.Price,
		Open:       dto.Open,
		High:       dto.High,
		Low:        dto.Low,
		Volume:     dto.Volume,
		Source:     dto.Source,
		RecordedAt: recordedAt,
	}, true
}

func (c *PriceConsumer) process(ctx context.Context, job priceJob) {
	started := time.Now()
	err := retryTransient(ctx, transientRetry, isTransient, func() error { return c.usecase.Handle(ctx, job.input) })
	c.stats.busyNanos.Add(int64(time.Since(started)))

	if err != nil {
		c.stats.failed.Add(1)
		if ctx.Err() != nil {
			// Backend đang tắt giữa lúc thử lại: trả tick về queue, lần chạy sau xử lý
			job.delivery.Nack(false, true)
			return
		}
		// Lỗi dữ liệu (symbol chưa đăng ký, giá sai) hoặc lỗi hạ tầng kéo dài quá transientGiveUp -> DLQ;
		// job đẩy lại DLQ định kỳ sẽ thử lại tick lỗi hạ tầng sau
		log.Printf("⚠️ Lỗi xử lý tick %s, chuyển vào DLQ: %v", job.input.Symbol, err)
		job.delivery.Nack(false, false)
		return
	}
	c.stats.processed.Add(1)
	job.delivery.Ack(false)
}

// logStats: số tick đã lưu / lỗi trong phút qua, thời gian xử lý trung bình và số message còn tồn trong queue
// (tồn tăng dần qua các phút = backend ghi không kịp).
func (c *PriceConsumer) logStats() {
	processed := c.stats.processed.Swap(0)
	failed := c.stats.failed.Swap(0)
	busy := time.Duration(c.stats.busyNanos.Swap(0))
	if processed+failed == 0 {
		return
	}

	backlog := "?"
	if n, err := c.queueDepth(); err == nil {
		backlog = strconv.Itoa(n)
	}
	log.Printf("📥 %s qua: lưu %d tick (%.0f/giây), lỗi %d, xử lý TB %s/tick, tồn trong queue: %s",
		statsInterval, processed, float64(processed)/statsInterval.Seconds(), failed,
		(busy / time.Duration(processed+failed)).Round(10*time.Microsecond), backlog)
}

// queueDepth hỏi số message chờ trên channel riêng (không dùng chung channel đang consume / ack).
func (c *PriceConsumer) queueDepth() (int, error) {
	ch, err := c.conn.Channel()
	if err != nil {
		return 0, err
	}
	defer ch.Close()
	q, err := ch.QueueDeclarePassive(c.queue, true, false, false, false, nil)
	if err != nil {
		return 0, err
	}
	return q.Messages, nil
}

func isTransient(err error) bool {
	var appErr *apperror.AppError
	return errors.As(err, &appErr) && appErr.Code == apperror.CodeInternal
}
