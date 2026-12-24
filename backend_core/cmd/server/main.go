package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/config"
	httpdelivery "github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/handler"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/middleware"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/rabbitmq"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/internal/infrastructure"
	"github.com/nguyentrongtuyen3101/backend_core/internal/repository/cached"
	"github.com/nguyentrongtuyen3101/backend_core/internal/repository/postgres"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/admin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/analytics"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/auth"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/maintenance"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/market"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/processor"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/profile"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/watchlist"
)

// httpShutdownTimeout: thời gian chờ các request đang xử lý hoàn tất khi tắt service.
const httpShutdownTimeout = 5 * time.Second

// dlqRedriveBatch: số message tối đa đẩy lại mỗi queue trong 1 lượt (lượt sau làm tiếp phần còn lại)
const dlqRedriveBatch = 5000

func main() {
	log.SetOutput(os.Stdout)

	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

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

	// Đệm tra mã trong RAM: mỗi tick giá đều tra mã, đồng bộ danh mục thì tự xoá đệm
	symbolRepo := cached.NewSymbolRepository(postgres.NewSymbolRepository(pgPool), 5*time.Minute)
	priceRepo := postgres.NewPriceRepository(pgPool)
	candleRepo := postgres.NewCandleRepository(pgPool)
	principalRepo := postgres.NewPrincipalRepository(pgPool)
	predictionRepo := postgres.NewPredictionRepository(pgPool)

	// Giá lưu xong được phát realtime cho các kết nối SSE đang xem mã đó
	priceHub := infrastructure.NewPriceHub()
	ingestPriceUsecase := processor.NewIngestPriceUsecase(priceRepo, symbolRepo, priceHub)
	syncSymbolsUsecase := processor.NewSyncSymbolsUsecase(symbolRepo)
	aggregateCandleUsecase := analytics.NewAggregateCandleUsecase(candleRepo, cfg.CandleStartupLookback)
	purgeOldDataUsecase := maintenance.NewPurgeOldDataUsecase(postgres.NewRetentionRepository(pgPool), retentionPolicy(cfg.Retention))

	marketHandler := handler.NewMarketHandler(
		market.NewListSymbolsUsecase(symbolRepo),
		market.NewGetLatestPriceUsecase(symbolRepo, priceRepo),
		market.NewGetCandlesUsecase(symbolRepo, candleRepo),
		analytics.NewCalculateIndicatorUsecase(symbolRepo, candleRepo),
		market.NewGetPredictionsUsecase(symbolRepo, predictionRepo),
		market.NewTopSymbolsUsecase(symbolRepo),
		market.NewTopSignalsUsecase(predictionRepo),
		market.NewPredictionAccuracyUsecase(symbolRepo, predictionRepo),
	)
	analysisRepo := postgres.NewAnalysisRepository(pgPool)
	riskUsecase := analytics.NewRiskUsecase(symbolRepo, analysisRepo)
	if cfg.App.Env == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	authenticate := middleware.Authenticate(
		newTokenVerifier(ctx, cfg),
		auth.NewResolvePrincipalUsecase(principalRepo, cfg.Entra.BootstrapAdminOIDs),
	)
	// Hồ sơ người dùng trên Entra (Graph). Gán interface chỉ khi có thật: *GraphDirectory nil bọc trong interface
	// sẽ thành interface khác nil
	var userDirectory domain.UserDirectory
	var profileDirectory domain.ProfileDirectory
	if graph := newGraphDirectory(cfg); graph != nil {
		userDirectory, profileDirectory = graph, graph
	}
	principalAdminRepo := postgres.NewPrincipalAdminRepository(pgPool)

	httpServer := &http.Server{
		Addr: ":" + cfg.App.Port,
		Handler: httpdelivery.NewRouter(
			marketHandler,
			handler.NewStreamHandler(priceHub),
			handler.NewWatchlistHandler(watchlist.NewUsecase(symbolRepo, postgres.NewWatchlistRepository(pgPool))),
			handler.NewAdminHandler(
				admin.NewUsersUsecase(principalAdminRepo, userDirectory),
				admin.NewSystemUsecase(
					postgres.NewSystemStatsRepository(pgPool),
					rmqConn,
					[]string{
						cfg.RabbitMQ.Queue, cfg.RabbitMQ.Queue + ".dlq",
						cfg.RabbitMQ.QueueSymbolSync, cfg.RabbitMQ.QueueSymbolSync + ".dlq",
						cfg.QueueML,
					},
					[]admin.ServiceProbe{
						infrastructure.NewHTTPServiceProbe("Data Collector", cfg.DataCollectorURL),
						infrastructure.NewHTTPServiceProbe("ML Service", cfg.MLServiceURL),
					},
					priceHub,
				),
				admin.NewStatsUsecase(principalAdminRepo, profileDirectory),
				admin.NewMLMonitorUsecase(infrastructure.NewMLServiceClient(cfg.MLServiceURL), postgres.NewMLMonitorRepository(pgPool)),
			),
			handler.NewProfileHandler(profile.NewUsecase(profileDirectory)),
			handler.NewAnalysisHandler(analytics.NewAnomaliesUsecase(analysisRepo), riskUsecase),
			authenticate,
		),
		ReadHeaderTimeout: 10 * time.Second,
		// Không đặt WriteTimeout: kết nối SSE mở lâu dài
	}
	// Shutdown chờ mọi kết nối kết thúc mà SSE không tự kết thúc -> đóng hub để các luồng SSE thoát
	httpServer.RegisterOnShutdown(priceHub.Close)

	priceConsumer := rabbitmq.NewPriceConsumer(rmqConn, ingestPriceUsecase, cfg.RabbitMQ.Queue, cfg.RabbitMQ.PriceWorkers)
	symbolConsumer := rabbitmq.NewSymbolConsumer(rmqConn, syncSymbolsUsecase, cfg.RabbitMQ.QueueSymbolSync)

	// Job gộp nến chạy theo lịch, dùng chung ctx: khi shutdown, query đang chạy bị huỷ theo ctx.
	scheduler := infrastructure.NewCronScheduler()
	if _, err := scheduler.AddFunc(cfg.CandleCron, func() {
		n, err := aggregateCandleUsecase.Run(ctx)
		if err != nil {
			log.Printf("❌ Lỗi gộp nến: %v", err)
			return
		}
		if n > 0 {
			log.Printf("🕯️ Đã gộp %d nến", n)
		}
	}); err != nil {
		log.Fatalf("❌ CANDLE_AGGREGATION_CRON=%q không hợp lệ: %v", cfg.CandleCron, err)
	}
	log.Printf("📅 Job gộp nến đã lập lịch: %s", cfg.CandleCron)

	// Job dọn dữ liệu giá cũ, mỗi ngày 1 lần
	if _, err := scheduler.AddFunc(cfg.Retention.Cron, func() {
		started := time.Now()
		res, err := purgeOldDataUsecase.Run(ctx)
		if err != nil {
			log.Printf("❌ Lỗi dọn dữ liệu cũ (đã xoá %d dòng trước khi lỗi): %v", res.Total(), err)
			return
		}
		log.Printf("🧹 Đã dọn dữ liệu cũ trong %s: %d tick, nến %v", time.Since(started).Round(time.Millisecond), res.Prices, res.Candles)
	}); err != nil {
		log.Fatalf("❌ RETENTION_CRON=%q không hợp lệ: %v", cfg.Retention.Cron, err)
	}
	p := purgeOldDataUsecase.Policy()
	log.Printf("📅 Job dọn dữ liệu cũ đã lập lịch: %s (giữ tick %s, nến %v; 0 / không có = giữ mãi)", cfg.Retention.Cron, p.Prices, p.Candles)

	// Hồ sơ rủi ro từng mã: tính lại mỗi giờ từ nến 1 giờ, và 1 lần ngay khi khởi động
	refreshRisk := func() {
		started := time.Now()
		n, err := riskUsecase.Refresh(ctx)
		if err != nil {
			log.Printf("❌ Lỗi tính hồ sơ rủi ro: %v", err)
			return
		}
		log.Printf("📊 Đã tính hồ sơ rủi ro %d mã trong %s", n, time.Since(started).Round(time.Millisecond))
	}
	if _, err := scheduler.AddFunc(cfg.RiskCron, refreshRisk); err != nil {
		log.Fatalf("❌ RISK_CRON=%q không hợp lệ: %v", cfg.RiskCron, err)
	}
	log.Printf("📅 Job tính hồ sơ rủi ro đã lập lịch: %s", cfg.RiskCron)
	go refreshRisk()

	// Đẩy lại DLQ: message vào DLQ vì lỗi hạ tầng kéo dài (DB ngừng quá 5 phút) được xử lý lại khi hệ thống lên
	redriveDLQ := func() {
		for _, q := range []string{cfg.RabbitMQ.Queue, cfg.RabbitMQ.QueueSymbolSync} {
			res, err := rmqConn.Redrive(q, cfg.DLQRedriveMaxAttempts, dlqRedriveBatch)
			if err != nil {
				log.Printf("❌ Lỗi đẩy lại %s.dlq: %v", q, err)
				continue
			}
			if res.Moved > 0 || res.Kept > 0 {
				log.Printf("♻️ %s.dlq: đẩy lại %d message, giữ lại %d (đã thử đủ %d lần)", q, res.Moved, res.Kept, cfg.DLQRedriveMaxAttempts)
			}
		}
	}
	if _, err := scheduler.AddFunc(cfg.DLQRedriveCron, redriveDLQ); err != nil {
		log.Fatalf("❌ DLQ_REDRIVE_CRON=%q không hợp lệ: %v", cfg.DLQRedriveCron, err)
	}
	log.Printf("📅 Job đẩy lại DLQ đã lập lịch: %s (mỗi message tối đa %d lần)", cfg.DLQRedriveCron, cfg.DLQRedriveMaxAttempts)

	scheduler.Start()

	log.Println("🚀 Backend Core đang chạy, lắng nghe RabbitMQ...")

	// Chạy 2 consumer + HTTP server song song - mỗi cái block trong goroutine riêng,
	// dùng chung 1 ctx nên cùng dừng khi có tín hiệu shutdown.
	var wg sync.WaitGroup
	wg.Add(3)

	go func() {
		defer wg.Done()
		go func() {
			<-ctx.Done()
			shutdownCtx, cancel := context.WithTimeout(context.Background(), httpShutdownTimeout)
			defer cancel()
			if err := httpServer.Shutdown(shutdownCtx); err != nil {
				log.Printf("⚠️ HTTP server tắt không gọn: %v", err)
			}
		}()

		log.Printf("🌐 HTTP API lắng nghe tại :%s", cfg.App.Port)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			// Không mở được cổng (vd đã bị chiếm) -> dừng cả service thay vì chạy thiếu API
			log.Printf("❌ HTTP server lỗi: %v", err)
			stop()
		}
	}()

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

	// Chờ lượt gộp nến đang chạy (nếu có) kết thúc trước khi đóng pool Postgres
	<-scheduler.Stop().Done()
	log.Println("✅ Backend Core đã dừng thành công")
}

// newTokenVerifier trả về nil (chỉ dùng được API công khai) khi chưa cấu hình Entra ở môi trường dev.
// Production bắt buộc phải có, không thì toàn bộ API cần đăng nhập sẽ không dùng được.
func newTokenVerifier(ctx context.Context, cfg *config.Config) middleware.TokenVerifier {
	if cfg.Entra.IssuerURI == "" || cfg.Entra.Audience == "" {
		if cfg.App.Env == "production" {
			log.Fatal("❌ Thiếu ENTRA_ISSUER_URI hoặc ENTRA_AUDIENCE")
		}
		log.Println("⚠️  Chưa cấu hình ENTRA_ISSUER_URI/ENTRA_AUDIENCE: chỉ dùng được API công khai (Guest)")
		return nil
	}

	verifier, err := infrastructure.NewEntraTokenVerifier(ctx, cfg.Entra)
	if err != nil {
		log.Fatalf("❌ Không khởi tạo được xác thực Entra: %v", err)
	}
	return verifier
}

// retentionPolicy đổi số ngày trong config sang chính sách dọn dữ liệu.
func retentionPolicy(rc config.RetentionConfig) maintenance.RetentionPolicy {
	days := func(n int32) time.Duration { return time.Duration(n) * 24 * time.Hour }
	return maintenance.RetentionPolicy{
		Prices: days(rc.PricesDays),
		Candles: map[string]time.Duration{
			domain.Timeframe1m.Name: days(rc.Candles1mDays),
			domain.Timeframe5m.Name: days(rc.Candles5mDays),
		},
	}
}

// newGraphDirectory trả về nil (không có tên / email / hồ sơ người dùng) khi chưa cấu hình ENTRA_GRAPH_CLIENT_SECRET.
func newGraphDirectory(cfg *config.Config) *infrastructure.GraphDirectory {
	e := cfg.Entra
	if e.GraphClientSecret == "" || e.GraphClientID == "" || e.GraphTenantID == "" {
		log.Println("⚠️  Chưa cấu hình ENTRA_GRAPH_CLIENT_SECRET: không có tên / email / hồ sơ người dùng")
		return nil
	}
	if e.ExtensionsAppID == "" {
		log.Println("⚠️  Chưa cấu hình ENTRA_EXTENSIONS_APP_ID: hồ sơ chỉ có tên, email, tỉnh/thành")
	}
	return infrastructure.NewGraphDirectory(e.GraphTenantID, e.GraphClientID, e.GraphClientSecret, e.ExtensionsAppID)
}
