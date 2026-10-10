const moment = require("moment-timezone");
const config = require("../config");

/**
 * SSI Stream Transformer - đổi message streaming của SSI FastConnect thành dữ liệu giá chuẩn (cùng shape với
 * ssi.collector / market-index.job để validator, publisher và backend dùng chung).
 *
 * Kênh dùng:
 *  - X-TRADE: mỗi lệnh khớp của 1 mã - LastPrice, LastVol, TotalVol (khối lượng khớp LŨY KẾ trong ngày).
 *    Nến 1 phút tự ghép ở đây; kênh B của SSI cũng chỉ là từng lệnh khớp (Volume = LastVol) nên không dùng.
 *  - MI: giá trị chỉ số, TotalQtty (khối lượng khớp lũy kế trong ngày) - mỗi chỉ số 1 snapshot / phút.
 */

/** "09/10/2026" + "14:29:11" (giờ VN) -> moment đầu phút, null nếu sai định dạng. */
const parseMinute = (tradingDate, time) => {
  const m = moment.tz(`${tradingDate} ${time}`, "DD/MM/YYYY HH:mm:ss", true, config.trading.timezone);
  return m.isValid() ? m.startOf("minute") : null;
};

/** Ngày giao dịch hôm nay theo định dạng SSI (DD/MM/YYYY). */
const todayTradingDate = (now = moment()) => now.tz(config.trading.timezone).format("DD/MM/YYYY");

/**
 * Message Broadcast của hub -> {type, content}. Content của SSI là chuỗi JSON lồng trong chuỗi JSON.
 * @returns {{type: string, content: object} | null}
 */
const parseBroadcast = (arg) => {
  let outer = arg;
  if (typeof outer === "string") outer = JSON.parse(outer);
  if (!outer?.DataType || outer.Content == null) return null;
  const content = typeof outer.Content === "string" ? JSON.parse(outer.Content) : outer.Content;
  return { type: outer.DataType, content };
};

/** Lệnh khớp X-TRADE -> dữ liệu cần để ghép nến, null nếu thiếu / sai. */
const toTrade = (c) => {
  const minute = parseMinute(c.TradingDate, c.Time);
  const price = Number(c.LastPrice);
  const lastVol = Number(c.LastVol);
  const totalVol = Number(c.TotalVol);
  if (!c.Symbol || !minute || !(price > 0) || !(totalVol >= 0) || !(lastVol >= 0)) return null;
  return { symbol: c.Symbol, tradingDate: c.TradingDate, minute, price, lastVol, totalVol };
};

/**
 * Ghép lệnh khớp thành nến 1 phút cho từng mã.
 * Khối lượng nến = TotalVol hiện tại - TotalVol cuối phút trước: đúng kể cả khi lỡ vài message (không cộng dồn
 * LastVol). Lần đầu thấy 1 mã giữa phiên (vừa kết nối) thì chưa biết TotalVol đầu phút -> phút đó chỉ làm mốc,
 * KHÔNG gửi (gửi sẽ ghi đè nến đúng trong DB bằng khối lượng thiếu); trừ khi đó là lệnh khớp đầu tiên trong
 * ngày (TotalVol = LastVol) thì mốc là 0.
 */
class TradeBarBuilder {
  constructor() {
    this.bars = new Map(); // symbol -> trạng thái nến đang ghép
  }

  /** Quên mọi mốc - gọi khi kết nối lại (có thể đã lỡ lệnh khớp trong lúc mất kết nối). */
  reset() {
    this.bars.clear();
  }

  /**
   * @param {ReturnType<typeof toTrade>} trade
   * @returns {object | null} dữ liệu giá của nến hiện tại (đủ để publish), null nếu chưa gửi được
   */
  apply(trade) {
    const prev = this.bars.get(trade.symbol);
    const minuteMs = trade.minute.valueOf();

    // Lệnh trễ của phút đã qua: nến đó đã gửi bản cuối, bỏ qua
    if (prev && prev.tradingDate === trade.tradingDate && minuteMs < prev.minuteMs) return null;

    let bar = prev;
    if (!prev || prev.tradingDate !== trade.tradingDate || minuteMs > prev.minuteMs) {
      const firstOfDay = trade.totalVol === trade.lastVol;
      const sameDay = prev && prev.tradingDate === trade.tradingDate;
      bar = {
        tradingDate: trade.tradingDate,
        minuteMs,
        minute: trade.minute,
        open: trade.price,
        high: trade.price,
        low: trade.price,
        close: trade.price,
        // Mốc khối lượng đầu phút: cuối phút trước (đã theo dõi liên tục) / 0 nếu là lệnh đầu ngày
        startTotal: sameDay ? prev.lastTotal : firstOfDay ? 0 : null,
        lastTotal: trade.totalVol,
      };
      if (!sameDay && !firstOfDay) bar.partial = true; // vừa kết nối giữa phiên -> phút này không đủ dữ liệu
      this.bars.set(trade.symbol, bar);
    } else {
      bar.high = Math.max(bar.high, trade.price);
      bar.low = Math.min(bar.low, trade.price);
      bar.close = trade.price;
      bar.lastTotal = Math.max(bar.lastTotal, trade.totalVol);
    }

    if (bar.partial) return null;
    return {
      symbol: trade.symbol,
      price: bar.close,
      open: bar.open,
      high: bar.high,
      low: bar.low,
      close: bar.close,
      volume: Math.max(0, bar.lastTotal - bar.startTotal),
      source: "ssi",
      timestamp: bar.minute.toISOString(),
      session: bar.minute.format("HH:mm") <= config.trading.morningEnd ? "morning" : "afternoon",
    };
  }
}

/** Snapshot chỉ số MI -> dữ liệu giá (1 snapshot / phút, cùng shape với market-index.job), null nếu sai. */
const toIndexPrice = (c) => {
  const minute = parseMinute(c.TradingDate, c.Time);
  const value = Number(c.IndexValue);
  if (!c.IndexId || !minute || !(value > 0)) return null;
  return {
    symbol: c.IndexId,
    price: value,
    volume: Number(c.TotalQtty) || 0,
    open: null,
    high: null,
    low: null,
    change: Number(c.Change) || 0,
    ratioChange: Number(c.RatioChange) || 0,
    advances: parseInt(c.Advances || 0, 10),
    declines: parseInt(c.Declines || 0, 10),
    noChanges: parseInt(c.NoChanges || 0, 10),
    source: "ssi",
    timestamp: minute.toISOString(),
  };
};

module.exports = { parseBroadcast, toTrade, toIndexPrice, todayTradingDate, TradeBarBuilder };
