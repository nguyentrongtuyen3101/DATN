const moment = require("moment-timezone");
const config = require("../config");
const logger = require("../utils/logger");
const { shouldRunJob, getTodayString } = require("../utils/market-time");
const retry = require("../utils/retry");
const pricePublisher = require("../publishers/price.publisher");
const priceValidator = require("../validators/price.validator");
const { createSsiApi } = require("../auth/ssi.auth");
const symbolStore = require("../utils/symbol-store");
const ssiApi = require("../config/ssi-api");

// SSI chỉ chấp nhận pageSize 10, 20, 50, 100 hoặc 1000
const RECENT_PAGE_SIZE = 10;
const FULL_DAY_PAGE_SIZE = 1000;

/**
 * Thời điểm nến SSI -> đầu phút theo giờ VN.
 * SSI trả Time là lúc khớp lệnh cuối trong phút (vd 14:29:59), cắt về đầu phút (14:29:00)
 * để nến đang hình thành luôn có cùng recorded_at qua các lần poll -> backend upsert đúng 1 dòng.
 */
const parseBarTime = (bar) => {
  const time = moment.tz(
    `${bar.TradingDate} ${bar.Time}`,
    "DD/MM/YYYY HH:mm:ss",
    true,
    config.trading.timezone
  );
  return time.isValid() ? time.startOf("minute") : null;
};

const toPriceData = (symbol, bar, barTime) => ({
  symbol,
  price: parseFloat(bar.Close),
  open: parseFloat(bar.Open),
  high: parseFloat(bar.High),
  low: parseFloat(bar.Low),
  close: parseFloat(bar.Close),
  volume: parseFloat(bar.Volume || 0),
  source: "ssi",
  timestamp: barTime.toISOString(),
  session: barTime.format("HH:mm") <= config.trading.morningEnd ? "morning" : "afternoon",
});

/**
 * SSI Collector - Lấy nến 1 phút của cổ phiếu từ SSI IntradayOhlc
 */
class SsiCollector {
  constructor() {
    this.api = createSsiApi();
    // Mốc (ms) của nến cuối đã publish theo từng symbol. Nến này vẫn được gửi lại ở lần poll sau
    // vì có thể chưa đóng; backend upsert theo (symbol_id, recorded_at) nên không sinh bản ghi trùng.
    this.lastBarTime = {};
    this.running = false;
  }

  /**
   * Lấy nến mới cho nhiều symbol
   */
  async fetchPrices(symbols) {
    const symbolList = symbols || symbolStore.getSymbols();

    if (!await shouldRunJob()) {
      logger.info("⏸️ Ngoài giờ giao dịch, bỏ qua SSI collector");
      return;
    }

    if (symbolList.length === 0) {
      logger.warn("⚠️ Watchlist chưa sẵn sàng (đang chờ lấy danh mục từ SSI), bỏ qua lượt này");
      return;
    }

    // Rate limiter xếp hàng request SSI, danh sách dài có thể chạy lâu hơn chu kỳ cron -> không chạy chồng
    if (this.running) {
      logger.warn("⚠️ Lượt SSI trước chưa xong, bỏ qua lượt này");
      return;
    }
    this.running = true;

    logger.info(`📡 Đang lấy giá từ SSI cho ${symbolList.length} symbols...`);

    try {
      const results = await Promise.allSettled(
        symbolList.map(symbol => this.fetchSingleSymbol(symbol))
      );

      const successful = results.filter(r => r.status === "fulfilled").length;
      const bars = results.reduce((sum, r) => sum + (r.status === "fulfilled" ? r.value : 0), 0);
      logger.info(`✅ SSI Collector hoàn thành: ${successful}/${symbolList.length} symbol, ${bars} nến đã publish`);
    } catch (error) {
      logger.error("❌ SSI Collector lỗi tổng:", error.message);
    } finally {
      this.running = false;
    }
  }

  /**
   * Publish các nến chưa gửi (kể cả nến cuối đang hình thành) của 1 symbol.
   * @param {string} symbol
   * @param {string} date - dd/MM/yyyy, mặc định hôm nay theo giờ VN
   * @returns {Promise<number>} số nến đã publish
   */
  async fetchSingleSymbol(symbol, date = getTodayString()) {
    return retry(async () => {
      const bars = await this.fetchBarsSince(symbol, date, this.lastBarTime[symbol]);

      if (bars.length === 0) {
        logger.debug(`⏸️ ${symbol} chưa có nến nào trong ngày ${date}`);
        return 0;
      }

      let published = 0;
      for (const { bar, time } of bars) {
        const priceData = toPriceData(symbol, bar, time);

        if (!priceValidator.validate(priceData)) {
          logger.warn(`❌ Dữ liệu ${symbol} lúc ${time.format("HH:mm")} không hợp lệ`);
          continue;
        }

        await pricePublisher.publishPrice(priceData);
        this.lastBarTime[symbol] = time.valueOf();
        published++;
      }

      logger.debug(`📊 Đã publish ${published} nến ${symbol}, giá mới nhất: ${bars[bars.length - 1].bar.Close}`);
      return published;
    }, { operation: `SSI-${symbol}` });
  }

  /**
   * Lấy các nến có thời điểm >= since, sắp xếp cũ -> mới.
   * - Chưa có mốc (lần đầu / sau restart): lấy cả ngày để bù nến bị lỡ.
   * - Đã có mốc: SSI trả nến mới nhất trước, 10 nến đủ cho chu kỳ poll 1 phút. Nếu cả 10 đều
   *   mới hơn mốc (poll bị trễ, hoặc sang ngày mới) thì lấy lại cả ngày để không bị hở nến.
   */
  async fetchBarsSince(symbol, date, since) {
    let bars = await this.fetchIntradayPage(symbol, date, since ? RECENT_PAGE_SIZE : FULL_DAY_PAGE_SIZE);

    if (since && bars.length === RECENT_PAGE_SIZE && bars.every(b => b.time.valueOf() > since)) {
      bars = await this.fetchIntradayPage(symbol, date, FULL_DAY_PAGE_SIZE);
    }

    return bars
      .filter(b => !since || b.time.valueOf() >= since)
      .sort((a, b) => a.time.valueOf() - b.time.valueOf());
  }

  async fetchIntradayPage(symbol, date, pageSize) {
    const response = await this.api.get(ssiApi.MARKET.INTRADAY_OHLC, {
      params: {
        symbol,
        fromDate: date,
        toDate: date,
        pageIndex: 1,
        pageSize,
        ascending: false,
      },
    });

    const rows = response.data?.data || [];
    return rows
      .map(bar => ({ bar, time: parseBarTime(bar) }))
      .filter(b => b.time);
  }

  /**
   * Fallback khi SSI lỗi
   */
  async fallbackToCafef(symbols) {
    logger.info("🔄 Chuyển sang fallback CAFEF...");
    const cafefCollector = require("./cafef.collector");
    return cafefCollector.fetchPrices(symbols);
  }
}

module.exports = new SsiCollector();
