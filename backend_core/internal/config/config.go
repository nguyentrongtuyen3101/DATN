package config

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type AppConfig struct {
	Env  string
	Port string
	Name string
}

type DBConfig struct {
	Host     string
	Port     string
	User     string
	Password string
	Name     string
	SSLMode  string
	MaxConns int32
	MinConns int32
}

type RabbitMQConfig struct {
	URL             string
	Exchange        string // exchange cho luồng giá (raw-prices)
	ExchangeType    string // kiểu exchange cho 2 luồng giá/symbol (fanout) - phải khớp Data_Collector
	Queue           string // queue Backend Core consume giá (data-processor-queue)
	ExchangeSymbols string // exchange cho luồng đồng bộ symbol (symbol-updates)
	QueueSymbolSync string // queue Backend Core consume symbol (symbol-sync-queue)
	DLX             string // dead letter exchange - message bị Nack không requeue sẽ vào <queue>.dlq
	PrefetchCount   int
	// Số goroutine ghi tick giá song song (tick chia theo mã, mỗi mã vẫn đúng thứ tự)
	PriceWorkers int
}

type EntraConfig struct {
	IssuerURI string // vd https://<tenant-id>.ciamlogin.com/<tenant-id>/v2.0
	Audience  string // Client ID của app registration
	JWKSURI   string // tuỳ chọn, để trống = tự tìm qua OpenID discovery của IssuerURI
	// Các oid được tự cấp role admin khi đăng nhập, để có admin đầu tiên mà không phải sửa DB tay
	BootstrapAdminOIDs []string
	// Microsoft Graph (tên / email người dùng cho trang quản trị) - app registration cần quyền Application
	// User.Read.All đã được admin consent. Secret để trống = không gọi Graph.
	GraphClientID     string // mặc định = Audience (dùng chung app registration)
	GraphClientSecret string
	GraphTenantID     string // mặc định lấy từ IssuerURI
	// Application (client) ID của app "b2c-extensions-app" (Entra tự tạo, lưu custom user attributes) -
	// để trống = không đọc / ghi được các thuộc tính tự tạo (thị trường quan tâm, năm sinh...)
	ExtensionsAppID string
}

type Config struct {
	App        AppConfig
	DB         DBConfig
	RabbitMQ   RabbitMQConfig
	Entra      EntraConfig
	CandleCron string
	RiskCron   string // tính lại hồ sơ rủi ro (mặc định mỗi giờ, phút thứ 7)
	// Đẩy lại message trong DLQ về queue chính (mặc định phút 15 và 45 mỗi giờ), mỗi message tối đa
	// DLQRedriveMaxAttempts lần - lỗi hạ tầng kéo dài được xử lý lại khi hệ thống lên, lỗi dữ liệu ở lại DLQ
	DLQRedriveCron        string
	DLQRedriveMaxAttempts int
	// Lượt gộp nến đầu tiên sau khi khởi động quét lại tick ghi trong khoảng này: chỉ cần phủ tick đã ghi nhưng chưa
	// kịp gộp ngay trước lần tắt (job chạy mỗi 30 giây); tick dồn trong queue lúc ngừng mang ingested_at mới nên vẫn
	// được gộp. Quét dài (24 giờ trước đây) = hàng triệu cặp (mã, phút), lượt đầu chạy hàng chục phút, nến đứng yên.
	CandleStartupLookback time.Duration
	Retention             RetentionConfig
	// Service khác để trang quản trị hỏi trạng thái (GET <url>/health)
	DataCollectorURL string
	MLServiceURL     string
	QueueML          string // queue của ML service (Data_Collector khai báo), chỉ để xem số message chờ
}

// RetentionConfig: số ngày giữ dữ liệu giá, 0 = giữ mãi. Nến 1h / 1d luôn giữ mãi (ít dòng).
type RetentionConfig struct {
	Cron          string
	PricesDays    int32
	Candles1mDays int32
	Candles5mDays int32
}

func Load() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("⚠️  Không tìm thấy file .env, dùng biến môi trường hệ thống")
	}

	cfg := &Config{
		App: AppConfig{
			Env:  getEnv("APP_ENV", "development"),
			Port: getEnv("APP_PORT", "8080"),
			Name: getEnv("APP_NAME", "backend_core"),
		},
		DB: DBConfig{
			Host:     getEnv("DB_HOST", "localhost"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     getEnv("DB_USER", ""),
			Password: getEnv("DB_PASSWORD", ""),
			Name:     getEnv("DB_NAME", ""),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
			MaxConns: getEnvInt32("DB_MAX_CONNS", 10),
			MinConns: getEnvInt32("DB_MIN_CONNS", 2),
		},
		RabbitMQ: RabbitMQConfig{
			URL:             getEnv("RABBITMQ_URL", ""),
			Exchange:        getEnv("RABBITMQ_EXCHANGE", "raw-prices"),
			ExchangeType:    getEnv("RABBITMQ_EXCHANGE_TYPE", "fanout"),
			Queue:           getEnv("RABBITMQ_QUEUE", "data-processor-queue"),
			ExchangeSymbols: getEnv("RABBITMQ_EXCHANGE_SYMBOLS", "symbol-updates"),
			QueueSymbolSync: getEnv("RABBITMQ_QUEUE_SYMBOL_SYNC", "symbol-sync-queue"),
			DLX:             getEnv("RABBITMQ_DLX", "dlx"),
			// Prefetch phải đủ lớn cho nhiều worker cùng có việc (mỗi consumer giữ tối đa chừng này message chưa ack)
			PrefetchCount: int(getEnvInt32("RABBITMQ_PREFETCH_COUNT", 200)),
			PriceWorkers:  int(getEnvInt32("RABBITMQ_PRICE_WORKERS", 4)),
		},
		Entra: EntraConfig{
			IssuerURI:          getEnv("ENTRA_ISSUER_URI", ""),
			Audience:           getEnv("ENTRA_AUDIENCE", ""),
			JWKSURI:            getEnv("ENTRA_JWKS_URI", ""),
			BootstrapAdminOIDs: getEnvList("BOOTSTRAP_ADMIN_OIDS"),
			GraphClientID:      getEnv("ENTRA_GRAPH_CLIENT_ID", getEnv("ENTRA_AUDIENCE", "")),
			GraphClientSecret:  getEnv("ENTRA_GRAPH_CLIENT_SECRET", ""),
			GraphTenantID:      getEnv("ENTRA_GRAPH_TENANT_ID", tenantFromIssuer(getEnv("ENTRA_ISSUER_URI", ""))),
			ExtensionsAppID:    getEnv("ENTRA_EXTENSIONS_APP_ID", ""),
		},
		CandleCron:            getEnv("CANDLE_AGGREGATION_CRON", "*/30 * * * * *"),
		RiskCron:              getEnv("RISK_CRON", "0 7 * * * *"),
		DLQRedriveCron:        getEnv("DLQ_REDRIVE_CRON", "0 15,45 * * * *"),
		DLQRedriveMaxAttempts: int(getEnvInt32("DLQ_REDRIVE_MAX_ATTEMPTS", 3)),
		CandleStartupLookback: getEnvDuration("CANDLE_STARTUP_LOOKBACK", time.Hour),
		DataCollectorURL:      getEnv("DATA_COLLECTOR_URL", "http://localhost:23001"),
		MLServiceURL:          getEnv("ML_SERVICE_URL", "http://localhost:28000"),
		QueueML:               getEnv("RABBITMQ_QUEUE_ML", "ml-service-queue"),
		Retention: RetentionConfig{
			Cron:          getEnv("RETENTION_CRON", "0 0 3 * * *"),
			PricesDays:    getEnvInt32("RETENTION_PRICES_DAYS", 30),
			Candles1mDays: getEnvInt32("RETENTION_CANDLES_1M_DAYS", 90),
			Candles5mDays: getEnvInt32("RETENTION_CANDLES_5M_DAYS", 365),
		},
	}

	log.Println("✅ Config loaded successfully")
	return cfg
}

// DSN trả về connection string Postgres chuẩn dùng cho pgx.
func (c *Config) DSN() string {
	return fmt.Sprintf(
		"postgres://%s:%s@%s:%s/%s?sslmode=%s", c.DB.User, c.DB.Password, c.DB.Host, c.DB.Port, c.DB.Name, c.DB.SSLMode,
	)
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvInt32(key string, fallback int32) int32 {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	var result int32
	_, err := fmt.Sscanf(v, "%d", &result)
	if err != nil {
		return fallback
	}
	return result
}

func getEnvDuration(key string, fallback time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		log.Printf("⚠️  %s=%q không hợp lệ (vd đúng: 24h, 90m), dùng mặc định %s", key, v, fallback)
		return fallback
	}
	return d
}

// getEnvList đọc danh sách cách nhau bằng dấu phẩy, bỏ phần tử rỗng.
func getEnvList(key string) []string {
	var list []string
	for _, item := range strings.Split(os.Getenv(key), ",") {
		if item = strings.TrimSpace(item); item != "" {
			list = append(list, item)
		}
	}
	return list
}

// tenantFromIssuer lấy tenant id từ issuer dạng https://<tenant-id>.ciamlogin.com/<tenant-id>/v2.0.
func tenantFromIssuer(issuer string) string {
	parts := strings.Split(strings.TrimSuffix(issuer, "/"), "/")
	if len(parts) >= 2 && parts[len(parts)-1] == "v2.0" {
		return parts[len(parts)-2]
	}
	return ""
}
