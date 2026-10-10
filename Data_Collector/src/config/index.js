require("dotenv").config();
const logger = require("../utils/logger");

const config = {
  app: {
    name: process.env.APP_NAME || "data-collector",
    port: parseInt(process.env.APP_PORT) || 3001,
    env: process.env.NODE_ENV || "development",
  },

  rabbitmq: {
    url: process.env.RABBITMQ_URL,
    exchangePrices: process.env.RABBITMQ_EXCHANGE_PRICES || "raw-prices",
    exchangeType: process.env.RABBITMQ_EXCHANGE_TYPE || "fanout",
    queueProcessor: process.env.RABBITMQ_QUEUE_PROCESSOR,
    queueML: process.env.RABBITMQ_QUEUE_ML,
    prefetch: parseInt(process.env.RABBITMQ_PREFETCH) || 10,
    reconnectDelay: parseInt(process.env.RABBITMQ_RECONNECT_DELAY_MS) || 5000,
    maxReconnectAttempts: parseInt(process.env.RABBITMQ_MAX_RECONNECT_ATTEMPTS) || 10,
    exchangeSymbols: process.env.RABBITMQ_EXCHANGE_SYMBOLS,
    queueSymbolSync: process.env.RABBITMQ_QUEUE_SYMBOL_SYNC,
    // Dead letter exchange - phải khớp RABBITMQ_DLX của backend_core
    dlx: process.env.RABBITMQ_DLX || "dlx",
    // Queue ML chưa có service đọc -> giới hạn để không phình vô hạn: message quá TTL hoặc vượt số lượng
    // tối đa thì RabbitMQ bỏ message cũ nhất. Không áp dụng cho queue backend (không được mất giá).
    mlQueueTtlMs: parseInt(process.env.RABBITMQ_ML_QUEUE_TTL_MS) || 24 * 60 * 60 * 1000,
    mlQueueMaxLength: parseInt(process.env.RABBITMQ_ML_QUEUE_MAX_LENGTH) || 100000,
  },

  ssi: {
    apiUrl: process.env.SSI_API_URL,
    accessJwt: process.env.SSI_ACCESS_JWT,
    consumerId: process.env.SSI_CONSUMER_ID,
    consumerSecret: process.env.SSI_CONSUMER_SECRET,
    timeout: parseInt(process.env.SSI_TIMEOUT_MS) || 8000,
    // Mã index (vd VN30) dùng làm watchlist REST - chỉ dùng khi streaming tắt / mất kết nối.
    // Để trống = poll toàn bộ ~1800 mã (rất chậm vì rate limit)
    watchlistIndex: (process.env.WATCHLIST_INDEX || "").trim(),
    // Streaming (SignalR) của SSI FastConnect: giá mọi cổ phiếu + chỉ số HOSE real-time
    streamEnabled: process.env.SSI_STREAM_ENABLED !== "false",
    streamUrl: process.env.SSI_STREAM_URL || "https://fc-datahub.ssi.com.vn/v2.0/signalr",
    // Mỗi mã gửi tối đa 1 bản cập nhật nến / khoảng này
    streamFlushMs: parseInt(process.env.SSI_STREAM_FLUSH_MS) || 1000,
  },

  cafef: {
    apiUrl: process.env.CAFEF_API_URL,
    timeout: parseInt(process.env.CAFEF_TIMEOUT_MS) || 10000,
  },

  cron: {
    stockPrice: process.env.CRON_STOCK_PRICE,
    marketIndex: process.env.CRON_MARKET_INDEX,
    symbolList: process.env.CRON_SYMBOL_LIST,
    cryptoList: process.env.CRON_CRYPTO_LIST,
  },

  trading: {
    timezone: process.env.TRADING_TIMEZONE || "Asia/Ho_Chi_Minh",
    morningStart: process.env.TRADING_MORNING_START || "09:00",
    morningEnd: process.env.TRADING_MORNING_END || "11:30",
    afternoonStart: process.env.TRADING_AFTERNOON_START || "13:00",
    afternoonEnd: process.env.TRADING_AFTERNOON_END || "14:45",
    days: process.env.TRADING_DAYS 
      ? process.env.TRADING_DAYS.split(",").map(d => parseInt(d.trim())) 
      : [1, 2, 3, 4, 5],
  },

  retry: {
    maxAttempts: parseInt(process.env.RETRY_MAX_ATTEMPTS) || 3,
    initialDelay: parseInt(process.env.RETRY_INITIAL_DELAY_MS) || 1000,
    maxDelay: parseInt(process.env.RETRY_MAX_DELAY_MS) || 15000,
  },

  rateLimit: {
    minInterval: parseInt(process.env.RATE_LIMIT_MIN_INTERVAL_MS) || 500,
  },
};

logger.info("✅ Configuration loaded successfully");
module.exports = config;