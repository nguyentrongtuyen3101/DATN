const WebSocket = require("ws");
const config = require("../config/binance-api");
const logger = require("../utils/logger");
const { transformBinanceKline } = require("../transformers/binance.transformer");
const pricePublisher = require("../publishers/price.publisher");
const priceValidator = require("../validators/price.validator");
const { backfill, backfillWindow, loadLastDataAt, saveLastDataAt } = require("../jobs/binance-backfill");

// Hàng trăm cặp gửi nến liên tục -> im lặng quá lâu là kết nối đã chết mà không báo đóng (mất mạng, đổi Wi-Fi...)
const SILENCE_TIMEOUT_MS = 60 * 1000;
const RECONNECT_MAX_MS = 60 * 1000;
const HANDSHAKE_TIMEOUT_MS = 15 * 1000;
const STATE_SAVE_INTERVAL_MS = 30 * 1000;
// Chờ luồng WebSocket chạy hẳn rồi mới lấy bù: nến mới nhất của mỗi cặp đến trước, nến cũ lấy bù đến sau
// -> backend không phát nến cũ ra màn hình người đang xem (chỉ lưu DB)
const BACKFILL_DELAY_MS = 5 * 1000;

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
    this.reconnectTimer = null;
    this.silenceTimer = null;
    this.connected = false;
    this.lastMessageAt = null;
    this.savedLastMessageAt = null;
    this.stateTimer = null;
    this.backfilling = false;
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

  isConnected() {
    return this.connected;
  }

  start() {
    this.stopped = false;
    clearTimeout(this.reconnectTimer);
    if (!this.stateTimer) {
      this.stateTimer = setInterval(() => this.saveState(), STATE_SAVE_INTERVAL_MS);
    }
    if (this.symbols.length === 0) {
      logger.warn("⚠️ [Binance] Chưa có cặp nào để theo dõi, chưa kết nối");
      return;
    }
    logger.info(`📡 [Binance] Đang kết nối WebSocket ${config.wsBaseUrl} cho ${this.symbols.length} cặp`);
    const ws = new WebSocket(config.wsBaseUrl, { handshakeTimeout: HANDSHAKE_TIMEOUT_MS });
    this.ws = ws;
    this.resetSilenceTimer(ws);

    ws.on("open", async () => {
      logger.info("✅ [Binance] Kết nối WebSocket thành công");
      this.connected = true;
      this.reconnectAttempts = 0;
      // Mốc phải lấy trước khi message mới đến: lần cuối nhận dữ liệu (lần đầu sau khi khởi động: đọc từ file)
      const lastDataAt = this.lastMessageAt ?? loadLastDataAt();
      await this.subscribeAll(ws);
      await new Promise((r) => setTimeout(r, BACKFILL_DELAY_MS));
      if (ws === this.ws) void this.runBackfill(lastDataAt);
    });

    ws.on("message", async (raw) => {
      this.lastMessageAt = Date.now();
      this.resetSilenceTimer(ws);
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
      if (ws !== this.ws) return; // kết nối cũ đã bị thay
      this.ws = null;
      this.connected = false;
      clearTimeout(this.silenceTimer);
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

  /** Thử lại mãi (5s, 10s, 20s... tối đa 60s): mất mạng bao lâu thì khi có mạng lại vẫn tự nối lại. */
  reconnect() {
    clearTimeout(this.reconnectTimer);
    const delay = Math.min(config.reconnectDelayMs * 2 ** this.reconnectAttempts, RECONNECT_MAX_MS);
    this.reconnectAttempts += 1;
    logger.info(`🔄 [Binance] Kết nối lại sau ${delay / 1000}s (lần ${this.reconnectAttempts})`);
    this.reconnectTimer = setTimeout(() => this.start(), delay);
  }

  resetSilenceTimer(ws) {
    clearTimeout(this.silenceTimer);
    this.silenceTimer = setTimeout(() => {
      if (ws !== this.ws) return;
      logger.warn(`⚠️ [Binance] Không nhận dữ liệu ${SILENCE_TIMEOUT_MS / 1000}s, đóng để kết nối lại`);
      ws.terminate();
    }, SILENCE_TIMEOUT_MS);
  }

  /** Lấy bù khoảng bị lỡ kể từ lastDataAt; đang lấy bù dở thì bỏ qua (lượt đang chạy đã gần đủ). */
  async runBackfill(lastDataAt) {
    const window = backfillWindow(lastDataAt, Date.now(), config.backfillMaxHours * 60 * 60 * 1000);
    if (!window || this.backfilling || this.symbols.length === 0) return;
    this.backfilling = true;
    try {
      await backfill(this.symbols.map((s) => s.toUpperCase()), window);
    } catch (error) {
      logger.error(`❌ [Binance] Lấy bù lỗi: ${error.message}`);
    } finally {
      this.backfilling = false;
    }
  }

  saveState() {
    if (!this.lastMessageAt || this.lastMessageAt === this.savedLastMessageAt) return;
    saveLastDataAt(this.lastMessageAt);
    this.savedLastMessageAt = this.lastMessageAt;
  }

  stop() {
    this.stopped = true;
    clearTimeout(this.reconnectTimer);
    clearTimeout(this.silenceTimer);
    clearInterval(this.stateTimer);
    this.stateTimer = null;
    this.saveState();
    if (this.ws) this.ws.close();
  }
}

module.exports = new BinanceCollector();
