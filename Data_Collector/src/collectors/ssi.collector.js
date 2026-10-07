const config = require("../config");
const logger = require("../utils/logger");
const { shouldRunJob } = require("../utils/market-time");
const retry = require("../utils/retry");
const pricePublisher = require("../publishers/price.publisher");
const priceValidator = require("../validators/price.validator");
const { createSsiApi } = require("../auth/ssi.auth");
const symbolStore = require("../utils/symbol-store");
const ssiApi = require("../config/ssi-api");

/**
 * Helper: lấy ngày hôm nay theo format dd/MM/yyyy
 */
const getTodayString = () => {
  const now = new Date();
  const dd = String(now.getDate()).padStart(2, "0");
  const mm = String(now.getMonth() + 1).padStart(2, "0");
  const yyyy = now.getFullYear();
  return `${dd}/${mm}/${yyyy}`;
};

/**
 * SSI Collector - Lấy giá cổ phiếu từ SSI
 */
class SsiCollector {
  constructor() {
    this.api = createSsiApi();
  }

  /**
   * Lấy giá hiện tại cho nhiều symbol
   */
  async fetchPrices(symbols) {
    const symbolList = symbols || symbolStore.getSymbols();

    if (!await shouldRunJob()) {
      logger.info("⏸️ Ngoài giờ giao dịch, bỏ qua SSI collector");
      return;
    }

    logger.info(
      `📡 Đang lấy giá từ SSI cho ${symbolList.length} symbols ` +
      `(${symbolStore.isDynamic() ? "dynamic từ SSI" : "fallback .env"})...`
    );

    try {
      const results = await Promise.allSettled(
        symbolList.map(symbol => this.fetchSingleSymbol(symbol))
      );

      const successful = results.filter(r => r.status === "fulfilled").length;
      logger.info(`✅ SSI Collector hoàn thành: ${successful}/${symbolList.length} symbol thành công`);
    } catch (error) {
      logger.error("❌ SSI Collector lỗi tổng:", error.message);
    }
  }

  /**
   * Lấy giá 1 symbol (cổ phiếu thường) qua IntradayOhlc
   */
  async fetchSingleSymbol(symbol) {
    return retry(async () => {
      const today = getTodayString();

      const response = await this.api.get(ssiApi.MARKET.INTRADAY_OHLC, {
        params: {
          symbol,
          fromDate: today,
          toDate: today,
          pageIndex: 1,
          pageSize: 100,
        },
      });

      const rawData = response.data;

      if (!rawData || !rawData.data || rawData.data.length === 0) {
        throw new Error(`Không có dữ liệu cho symbol ${symbol}`);
      }

      // Lấy record mới nhất (cuối mảng)
      const latest = rawData.data[rawData.data.length - 1];

      const priceData = {
        symbol: symbol,
        price: parseFloat(latest.Close),
        volume: parseFloat(latest.Volume || 0),
        open: parseFloat(latest.Open),
        high: parseFloat(latest.High),
        low: parseFloat(latest.Low),
        source: "ssi",
        timestamp: new Date().toISOString(),
        session: require("../utils/market-time").getCurrentSession(),
      };

      if (!priceValidator.validate(priceData)) {
        logger.warn(`❌ Dữ liệu ${symbol} không hợp lệ`);
        return;
      }

      await pricePublisher.publishPrice(priceData);
      logger.debug(`📊 Đã publish giá ${symbol}: ${priceData.price}`);

      return priceData;
    }, { operation: `SSI-${symbol}` });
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