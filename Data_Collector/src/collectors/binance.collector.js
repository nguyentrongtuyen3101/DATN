const WebSocket = require("ws");
const config = require("../config/binance-api");
const logger = require("../utils/logger");
const { transformBinanceTrade } = require("../transformers/binance.transformer");
const pricePublisher = require("../publishers/price.publisher");
const priceValidator = require("../validators/price.validator");

/**
 * Binance Collector - Lấy giá crypto real-time qua WebSocket
 */
class BinanceCollector {
  constructor() {
    this.ws = null;
    this.reconnectAttempts = 0;
    this.lastPublishedAt = {};  
    this.throttleMs = config.throttleMs || 1000; // mặc định 1 tick/giây mỗi symbol
  }

  buildStreamUrl() {
    const streams = config.symbols
      .map((s) => `${s}@${config.streamType}`)
      .join("/");
    return `${config.wsBaseUrl}?streams=${streams}`;
  }

  start() {
    const url = this.buildStreamUrl();
    logger.info(`📡 [Binance] Đang kết nối WebSocket: ${url}`);
    this.ws = new WebSocket(url);

    this.ws.on("open", () => {
      logger.info("✅ [Binance] Kết nối WebSocket thành công");
      this.reconnectAttempts = 0;
    });

    this.ws.on("message", async (raw) => {
      try {
        const msg = JSON.parse(raw);
        if (!msg.data) return;

        const priceData = transformBinanceTrade(msg.data);
        if (!priceData) return;

        // Throttle: bỏ qua tick nếu chưa đủ throttleMs kể từ lần publish trước của symbol này
        const now = Date.now();
        const last = this.lastPublishedAt[priceData.symbol] || 0;
        if (now - last < this.throttleMs) return;
        this.lastPublishedAt[priceData.symbol] = now;

        if (!priceValidator.validate(priceData)) {
          logger.warn(`❌ Dữ liệu Binance không hợp lệ: ${priceData?.symbol}`);
          return;
        }

        await pricePublisher.publishPrice(priceData);
        logger.debug(`📊 [Binance] Đã publish giá ${priceData.symbol}: ${priceData.price}`);
      } catch (err) {
        logger.error("❌ [Binance] Lỗi xử lý message:", err.message);
      }
    });

    this.ws.on("close", () => {
      logger.warn("⏸️ [Binance] WebSocket đóng, thử kết nối lại...");
      this.reconnect();
    });

    this.ws.on("error", (err) => {
      logger.error("❌ [Binance] WebSocket lỗi:", err.message);
    });
  }

  reconnect() {
    if (this.reconnectAttempts >= config.maxReconnectAttempts) {
      logger.error("❌ [Binance] Đã thử reconnect quá số lần cho phép, dừng lại");
      return;
    }
    this.reconnectAttempts += 1;
    setTimeout(() => this.start(), config.reconnectDelayMs);
  }

  stop() {
    if (this.ws) this.ws.close();
  }
}

module.exports = new BinanceCollector();
