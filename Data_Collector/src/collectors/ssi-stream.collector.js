const axios = require("axios");
const WebSocket = require("ws");
const config = require("../config");
const logger = require("../utils/logger");
const { getAccessToken } = require("../auth/ssi.auth");
const pricePublisher = require("../publishers/price.publisher");
const priceValidator = require("../validators/price.validator");
const symbolStore = require("../utils/symbol-store");
const {
  parseBroadcast,
  toTrade,
  toIndexPrice,
  todayTradingDate,
  TradeBarBuilder,
} = require("../transformers/ssi-stream.transformer");

const HUB = "FcMarketDataV2Hub";
// Lệnh khớp mọi cổ phiếu (tự ghép nến 1 phút) + chỉ số. Kênh MI hiện chỉ có chỉ số HOSE: chỉ số HNX vẫn lấy
// bằng REST (market-index.job bỏ qua chỉ số đang có dữ liệu streaming)
const CHANNELS = ["X-TRADE:ALL", "MI:ALL"];
const PROTOCOL = "1.3"; // ASP.NET SignalR đời cũ, theo SDK ssi-fcdata
// Server gửi "{}" giữ kết nối mỗi ~10 giây (KeepAliveTimeout 20s) -> im lặng quá lâu coi như đã đứt
const SILENCE_TIMEOUT_MS = 45 * 1000;
const RECONNECT_MIN_MS = 5 * 1000;
const RECONNECT_MAX_MS = 60 * 1000;
// Bản tin có thời điểm (đầu phút) cũ hơn chừng này không được tính là "đang có dữ liệu streaming"
const FRESH_DATA_MS = 3 * 60 * 1000;
const STATS_INTERVAL_MS = 60 * 1000;

/**
 * SSI Stream Collector - giá real-time của mọi cổ phiếu (X-TRADE) và chỉ số HOSE (MI) qua SignalR, thay cho
 * việc gọi REST từng mã (1800 mã x 500ms = 15 phút / lượt). Kết nối thủ công bằng ws (negotiate -> connect ->
 * start) thay vì dùng SDK ssi-fcdata (phụ thuộc thư viện websocket cũ).
 * Các job REST vẫn chạy làm dự phòng cho mã không có dữ liệu streaming gần đây (isFresh).
 */
class SsiStreamCollector {
  constructor() {
    this.ws = null;
    this.stopped = true;
    this.connected = false;
    this.reconnectDelay = RECONNECT_MIN_MS;
    this.reconnectTimer = null;
    this.silenceTimer = null;
    this.flushTimer = null;
    this.statsTimer = null;
    this.bars = new TradeBarBuilder();
    this.pending = new Map(); // "mã|phút" -> dữ liệu giá mới nhất chờ gửi
    this.lastSeen = new Map(); // mã -> lần cuối nhận dữ liệu streaming (ms)
    this.stats = { trades: 0, indices: 0, published: 0 };
  }

  start() {
    if (!this.stopped) return;
    this.stopped = false;
    this.flushTimer = setInterval(() => void this.flush(), config.ssi.streamFlushMs);
    this.statsTimer = setInterval(() => this.logStats(), STATS_INTERVAL_MS);
    void this.connect();
  }

  stop() {
    this.stopped = true;
    clearTimeout(this.reconnectTimer);
    clearTimeout(this.silenceTimer);
    clearInterval(this.flushTimer);
    clearInterval(this.statsTimer);
    if (this.ws) this.ws.terminate();
    void this.flush();
  }

  isConnected() {
    return this.connected;
  }

  /** Mã có dữ liệu streaming trong khoảng maxAgeMs gần đây -> job REST bỏ qua mã này. */
  /**
   * Đánh dấu mã có dữ liệu streaming - chỉ khi bản tin mang thời điểm gần đây. SSI có lúc gửi lặp lại bản tin cũ
   * (thời điểm đứng yên): nếu vẫn tính là "đang có streaming" thì job REST không lấy bù và mã đứng im cả phiên
   * (4/12/2026: 25 chỉ số HOSE dừng ở 09:02 suốt ngày dù luồng vẫn kết nối).
   */
  markSeen(symbol, dataTimeMs) {
    if (Date.now() - dataTimeMs < FRESH_DATA_MS) this.lastSeen.set(symbol, Date.now());
  }

  isFresh(symbol, maxAgeMs = 2 * 60 * 1000) {
    const seen = this.lastSeen.get(symbol);
    return seen !== undefined && Date.now() - seen < maxAgeMs;
  }

  async connect() {
    if (this.stopped) return;
    try {
      const token = await getAccessToken();
      const headers = { Authorization: `Bearer ${token}` };
      const connectionData = JSON.stringify([{ name: HUB.toLowerCase() }]);
      const query = (params) => new URLSearchParams({ clientProtocol: PROTOCOL, connectionData, ...params });

      const negotiate = (await axios.get(`${config.ssi.streamUrl}/negotiate?${query()}`, { headers, timeout: 10000 }))
        .data;
      if (!negotiate?.ConnectionToken) throw new Error("negotiate không trả ConnectionToken");

      const params = { transport: "webSockets", connectionToken: negotiate.ConnectionToken };
      const wsUrl = config.ssi.streamUrl.replace(/^http/, "ws");
      const ws = new WebSocket(`${wsUrl}/connect?${query({ ...params, tid: 10 })}`, { headers });
      this.ws = ws;

      ws.on("open", async () => {
        try {
          await axios.get(`${config.ssi.streamUrl}/start?${query(params)}`, { headers, timeout: 10000 });
          CHANNELS.forEach((channel, i) =>
            ws.send(JSON.stringify({ H: HUB, M: "SwitchChannels", A: [channel], I: i }))
          );
          this.connected = true;
          this.reconnectDelay = RECONNECT_MIN_MS;
          logger.info(`✅ [SSI Stream] Đã kết nối, đăng ký kênh ${CHANNELS.join(", ")}`);
        } catch (error) {
          logger.error(`❌ [SSI Stream] Lỗi bắt đầu phiên: ${error.message}`);
          ws.terminate();
        }
      });
      ws.on("message", (raw) => this.handleMessage(raw));
      ws.on("close", (code) => this.handleClose(ws, code));
      ws.on("error", (err) => logger.error(`❌ [SSI Stream] WebSocket lỗi: ${err.message}`));
      this.resetSilenceTimer(ws);
    } catch (error) {
      logger.error(`❌ [SSI Stream] Không kết nối được: ${error.response?.status || ""} ${error.message}`);
      this.scheduleReconnect();
    }
  }

  handleClose(ws, code) {
    if (ws !== this.ws) return;
    this.ws = null;
    this.connected = false;
    clearTimeout(this.silenceTimer);
    // Có thể đã lỡ lệnh khớp lúc mất kết nối -> bỏ mốc khối lượng, phút đầu sau khi nối lại không gửi
    this.bars.reset();
    if (this.stopped) return;
    logger.warn(`⏸️ [SSI Stream] Mất kết nối (mã ${code}), các mã HOSE/HNX/UPCOM tạm lấy bằng REST`);
    this.scheduleReconnect();
  }

  scheduleReconnect() {
    if (this.stopped) return;
    clearTimeout(this.reconnectTimer);
    logger.info(`🔄 [SSI Stream] Kết nối lại sau ${this.reconnectDelay / 1000}s`);
    this.reconnectTimer = setTimeout(() => void this.connect(), this.reconnectDelay);
    this.reconnectDelay = Math.min(this.reconnectDelay * 2, RECONNECT_MAX_MS);
  }

  resetSilenceTimer(ws) {
    clearTimeout(this.silenceTimer);
    this.silenceTimer = setTimeout(() => {
      logger.warn(`⚠️ [SSI Stream] Không nhận dữ liệu ${SILENCE_TIMEOUT_MS / 1000}s, đóng để kết nối lại`);
      ws.terminate();
    }, SILENCE_TIMEOUT_MS);
  }

  handleMessage(raw) {
    if (this.ws) this.resetSilenceTimer(this.ws);
    const text = raw.toString();
    if (text === "{}") return; // giữ kết nối

    let frame;
    try {
      frame = JSON.parse(text);
    } catch {
      return;
    }
    if (frame.E) logger.error(`❌ [SSI Stream] Lệnh ${frame.I} lỗi: ${frame.E}`);

    const today = todayTradingDate();
    for (const m of frame.M || []) {
      if (m.M !== "Broadcast") continue;
      try {
        const msg = parseBroadcast(m.A?.[0]);
        // Chỉ dữ liệu của hôm nay: lúc mới đăng ký, server gửi lại lệnh khớp / chỉ số cuối của phiên trước
        if (!msg || msg.content.TradingDate !== today) continue;
        if (msg.type === "X-TRADE") this.handleTrade(msg.content);
        else if (msg.type === "MI") this.handleIndex(msg.content);
      } catch (error) {
        logger.debug(`[SSI Stream] Bỏ qua message lỗi: ${error.message}`);
      }
    }
  }

  handleTrade(content) {
    const trade = toTrade(content);
    // Chỉ cổ phiếu đã đăng ký với backend (luồng có cả chứng quyền, phái sinh, trái phiếu...)
    if (!trade || !symbolStore.hasStock(trade.symbol)) return;
    this.stats.trades++;
    this.markSeen(trade.symbol, trade.minute.valueOf());
    const bar = this.bars.apply(trade);
    if (bar) this.pending.set(`${bar.symbol}|${bar.timestamp}`, bar);
  }

  handleIndex(content) {
    const price = toIndexPrice(content);
    if (!price || !symbolStore.hasIndex(price.symbol)) return;
    this.stats.indices++;
    this.markSeen(price.symbol, Date.parse(price.timestamp));
    this.pending.set(`${price.symbol}|${price.timestamp}`, price);
  }

  /** Gửi bản mới nhất của mỗi nến đang chờ: mỗi mã tối đa 1 bản / streamFlushMs, bản cuối của phút luôn được gửi. */
  async flush() {
    if (this.pending.size === 0) return;
    const batch = [...this.pending.values()];
    this.pending.clear();
    for (const priceData of batch) {
      if (!priceValidator.validate(priceData)) continue;
      try {
        await pricePublisher.publishPrice(priceData);
        this.stats.published++;
      } catch (error) {
        logger.error(`❌ [SSI Stream] Không publish được ${priceData.symbol}: ${error.message}`);
      }
    }
  }

  logStats() {
    const { trades, indices, published } = this.stats;
    if (trades + indices > 0) {
      logger.info(
        `📈 [SSI Stream] 1 phút qua: ${trades} lệnh khớp, ${indices} cập nhật chỉ số, ${published} bản tin giá đã gửi` +
          ` (${this.lastSeen.size} mã có dữ liệu)`
      );
    }
    this.stats = { trades: 0, indices: 0, published: 0 };
  }
}

module.exports = new SsiStreamCollector();
