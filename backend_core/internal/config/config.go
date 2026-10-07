package config

import (
	"fmt"
	"log"
	"os"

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
	Queue           string // queue Backend Core consume giá (data-processor-queue)
	ExchangeSymbols string // exchange cho luồng đồng bộ symbol (symbol-updates)
	QueueSymbolSync string // queue Backend Core consume symbol (symbol-sync-queue)
	PrefetchCount   int
}

type EntraConfig struct {
	IssuerURI string
	Audience  string
}

type Config struct {
	App        AppConfig
	DB         DBConfig
	RabbitMQ   RabbitMQConfig
	Entra      EntraConfig
	CandleCron string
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
			Queue:           getEnv("RABBITMQ_QUEUE", "data-processor-queue"),
			ExchangeSymbols: getEnv("RABBITMQ_EXCHANGE_SYMBOLS", "symbol-updates"),
			QueueSymbolSync: getEnv("RABBITMQ_QUEUE_SYMBOL_SYNC", "symbol-sync-queue"),
			PrefetchCount:   int(getEnvInt32("RABBITMQ_PREFETCH_COUNT", 10)),
		},
		Entra: EntraConfig{
			IssuerURI: getEnv("ENTRA_ISSUER_URI", ""),
			Audience:  getEnv("ENTRA_AUDIENCE", ""),
		},
		CandleCron: getEnv("CANDLE_AGGREGATION_CRON", "*/30 * * * * *"),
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
