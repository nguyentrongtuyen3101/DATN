const WebSocket = require("ws");
const config = require("../config/binance-api");
const logger = require("../utils/logger");
const { transformBinanceKline } = require("../transformers/binance.transformer");
const pricePublisher = require("../publishers/price.publisher");
const priceValidator = require("../validators/price.validator");

/**
 * Binance Collector - Lấy nến 1 phút của crypto real-time qua WebSocket (stream kline_1m).
 * Danh sách cặp do crypto-list.job đưa vào (top coin theo khối lượng, đổi mỗi ngày) qua setSymbols().
 */
class BinanceCollector {
  constructor() {
    this.ws = null;
    this.symbols = [];       // cặp đang theo dõi, chữ thường (btcusdt) đúng định dạng tên stream
    this.restarting = false; // đang chủ động đóng để kết nối lại với danh sách mới
    this.stopped = false;
    this.reconnectAttempts = 0;
    this.lastPublishedAt = {};
    this.throttleMs = config.throttleMs || 1000; // tối đa 1 bản cập nhật nến/throttleMs mỗi symbol
  }

  /**
   * Đăng ký luồng nến bằng message SUBSCRIBE theo từng đợt thay vì ghi hết lên URL: ~500 cặp làm URL dài
   * ~9KB, dễ bị từ chối. Giãn cách các đợt để không vượt giới hạn 5 message điều khiển / giây của Binance.
   */
  async subscribeAll(ws) {
    const streams = this.symbols.map((s) => `${s}@${config.streamType}`);
    for (let i = 0; i < streams.length; i += config.subscribeBatchSize) {
      if (ws !== this.ws || ws.readyState !== WebSocket.OPEN) return; // kết nối đã đổi / đóng giữa chừng
      const params = streams.slice(i, i + config.subscribeBatchSize);
      ws.send(JSON.stringify({ method: "SUBSCRIBE", params, id: i / config.subscribeBatchSize + 1 }));
      await new Promise((r) => setTimeout(r, config.subscribeIntervalMs));
    }
    logger.info(`✅ [Binance] Đã đăng ký luồng nến cho ${streams.length} cặp`);
  }

  /**
   * Đổi danh sách cặp theo dõi. Khác danh sách hiện tại thì đóng kết nối và mở lại, đăng ký lại từ đầu
   * (danh sách chỉ đổi tối đa 1 lần / ngày nên không cần tính phần chênh lệch để SUBSCRIBE / UNSUBSCRIBE).
   * @param {string[]} pairs vd ["BTCUSDT", "ETHUSDT"]
   */
  setSymbols(pairs) {
    const next = pairs.map((p) => p.toLowerCase());
    if (next.length === this.symbols.length && next.every((p, i) => p === this.symbols[i])) return;

    this.symbols = next;
    this.reconnectAttempts = 0;
    if (this.ws) {
      this.restarting = true;
      this.ws.close();
    } else {
      this.start();
    }
  }

  start() {
    this.stopped = false;
    if (this.symbols.length === 0) {
      logger.warn("⚠️ [Binance] Chưa có cặp nào để theo dõi, chưa kết nối");
      return;
    }
    logger.info(`📡 [Binance] Đang kết nối WebSocket ${config.wsBaseUrl} cho ${this.symbols.length} cặp`);
    const ws = new WebSocket(config.wsBaseUrl);
    this.ws = ws;

    ws.on("open", () => {
      logger.info("✅ [Binance] Kết nối WebSocket thành công");
      this.reconnectAttempts = 0;
      void this.subscribeAll(ws);
    });

    ws.on("message", async (raw) => {
      try {
        const msg = JSON.parse(raw);
        // Phản hồi SUBSCRIBE: {result: null, id} khi thành công, {error, id} khi lỗi
        if (msg.error) logger.error(`❌ [Binance] SUBSCRIBE lỗi (id ${msg.id}): ${JSON.stringify(msg.error)}`);
        if (!msg.data) return;

        const priceData = transformBinanceKline(msg.data);
        if (!priceData) return;

        // Throttle: bỏ qua bản cập nhật nếu chưa đủ throttleMs kể từ lần publish trước của symbol này.
        // Bỏ qua cũng không mất dữ liệu vì bản sau chứa số lũy kế của cả nến - riêng bản chốt nến
        // (isClosed) luôn được gửi để nến đã đóng trong DB đúng giá trị cuối cùng.
        const now = Date.now();
        const last = this.lastPublishedAt[priceData.symbol] || 0;
        if (!priceData.metadata.isClosed && now - last < this.throttleMs) return;
        this.lastPublishedAt[priceData.symbol] = now;

        if (!priceValidator.validate(priceData)) {
          logger.warn(`❌ Dữ liệu Binance không hợp lệ: ${priceData?.symbol}`);
          return;
        }

        await pricePublisher.publishPrice(priceData);
        logger.debug(
          `📊 [Binance] Đã publish nến ${priceData.symbol} ${priceData.recorded_at}: ` +
          `${priceData.price} (vol ${priceData.volume}${priceData.metadata.isClosed ? ", đã đóng" : ""})`
        );
      } catch (err) {
        logger.error("❌ [Binance] Lỗi xử lý message:", err.message);
      }
    });

    ws.on("close", () => {
      this.ws = null;
      if (this.stopped) return;
      if (this.restarting) {
        this.restarting = false;
        logger.info(`🔄 [Binance] Kết nối lại với ${this.symbols.length} cặp mới`);
        this.start();
        return;
      }
      logger.warn("⏸️ [Binance] WebSocket đóng, thử kết nối lại...");
      this.reconnect();
    });

    ws.on("error", (err) => {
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
    this.stopped = true;
    if (this.ws) this.ws.close();
  }
}

module.exports = new BinanceCollector();
