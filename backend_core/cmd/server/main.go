package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/nguyentrongtuyen3101/backend_core/internal/config"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/rabbitmq"
	"github.com/nguyentrongtuyen3101/backend_core/internal/infrastructure"
	"github.com/nguyentrongtuyen3101/backend_core/internal/repository/postgres"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/processor"
)

func main() {
	log.SetOutput(os.Stdout)

	cfg := config.Load()

	pgPool, err := infrastructure.NewPostgresPool(cfg)
	if err != nil {
		log.Fatalf("❌ Không kết nối được Postgres: %v", err)
	}
	defer pgPool.Close()

	rmqConn, err := infrastructure.NewRabbitMQConn(cfg)
	if err != nil {
		log.Fatalf("❌ Không kết nối được RabbitMQ: %v", err)
	}
	defer rmqConn.Close()

	symbolRepo := postgres.NewSymbolRepository(pgPool)
	priceRepo := postgres.NewPriceRepository(pgPool)

	ingestPriceUsecase := processor.NewIngestPriceUsecase(priceRepo, symbolRepo)
	upsertSymbolUsecase := processor.NewUpsertSymbolUsecase(symbolRepo)

	priceConsumer := rabbitmq.NewPriceConsumer(rmqConn, ingestPriceUsecase, cfg.RabbitMQ.Queue)
	symbolConsumer := rabbitmq.NewSymbolConsumer(rmqConn, upsertSymbolUsecase, cfg.RabbitMQ.QueueSymbolSync)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	log.Println("🚀 Backend Core đang chạy, lắng nghe RabbitMQ...")

	// Chạy 2 consumer song song - mỗi consumer block trong goroutine riêng,
	// dùng chung 1 ctx nên cả 2 cùng dừng khi có tín hiệu shutdown.
	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		if err := priceConsumer.Start(ctx); err != nil {
			log.Printf("❌ Price consumer dừng với lỗi: %v", err)
		}
	}()

	go func() {
		defer wg.Done()
		if err := symbolConsumer.Start(ctx); err != nil {
			log.Printf("❌ Symbol consumer dừng với lỗi: %v", err)
		}
	}()

	wg.Wait()
	log.Println("✅ Backend Core đã dừng thành công")
}
