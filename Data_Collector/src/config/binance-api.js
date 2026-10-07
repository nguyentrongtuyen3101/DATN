module.exports = {
  wsBaseUrl: process.env.BINANCE_WS_BASE_URL || "wss://stream.binance.com:9443/stream",
  symbols: (process.env.BINANCE_SYMBOLS || "btcusdt,ethusdt,bnbusdt").split(","),
  streamType: "trade",
  throttleMs: parseInt(process.env.BINANCE_THROTTLE_MS || "1000", 10),
  reconnectDelayMs: parseInt(process.env.BINANCE_RECONNECT_DELAY_MS || "5000", 10),
  maxReconnectAttempts: parseInt(process.env.BINANCE_MAX_RECONNECT_ATTEMPTS || "10", 10),
};