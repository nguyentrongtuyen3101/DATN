const axios = require("axios");
const config = require("../config");
const logger = require("../utils/logger");
const { shouldRunJob } = require("../utils/market-time");
const retry = require("../utils/retry");
const pricePublisher = require("../publishers/price.publisher");
const priceValidator = require("../validators/price.validator");
const symbolStore = require("../utils/symbol-store");

/**
 * CAFEF Collector - Fallback khi SSI down
 */
class CafefCollector {
  constructor() {
    this.api = axios.create({
      baseURL: config.cafef.apiUrl,
      timeout: config.cafef.timeout,
    });
  }

  async fetchPrices(symbols = symbolStore.getSymbols()) {
    if (!await shouldRunJob()) {
      logger.info("⏸️ Ngoài giờ giao dịch, bỏ qua CAFEF collector");
      return;
    }

    logger.info(`📡 [Fallback] Đang lấy giá từ CAFEF cho ${symbols.length} symbols...`);

    try {
      const results = await Promise.allSettled(
        symbols.map(symbol => this.fetchSingleSymbol(symbol))
      );

      const successful = results.filter(r => r.status === "fulfilled").length;
      logger.info(`✅ CAFEF Collector hoàn thành: ${successful}/${symbols.length}`);
    } catch (error) {
      logger.error("❌ CAFEF Collector lỗi:", error.message);
    }
  }

  async fetchSingleSymbol(symbol) {
    return retry(async () => {
      // CAFEF API mẫu cho lịch sử giá (có thể cần điều chỉnh endpoint)
      const response = await this.api.get("/du-lieu/Ajax/PageNew/DataHistory/PriceHistory.ashx", {
        params: {
          symbol: symbol,
          type: "stock"
        }
      });

      const data = response.data;

      if (!data || !data.length) {
        throw new Error(`Không có dữ liệu CAFEF cho ${symbol}`);
      }

      const latest = data[0]; // Lấy bản ghi mới nhất

      const priceData = {
        symbol: symbol,
        price: parseFloat(latest.Price || latest.close),
        volume: parseFloat(latest.Volume || 0),
        open: parseFloat(latest.Open),
        high: parseFloat(latest.High),
        low: parseFloat(latest.Low),
        source: "cafef",
        timestamp: new Date().toISOString(),
        session: require("../utils/market-time").getCurrentSession(),
      };

      if (!priceValidator.validate(priceData)) return;

      await pricePublisher.publishPrice(priceData);
      logger.debug(`📊 [CAFEF] Publish ${symbol}: ${priceData.price}`);

      return priceData;
    }, { operation: `CAFEF-${symbol}` });
  }
}

module.exports = new CafefCollector();