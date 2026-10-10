const cron = require("node-cron");
const config = require("../config");
const logger = require("../utils/logger");
const ssiCollector = require("../collectors/ssi.collector");
const ssiStream = require("../collectors/ssi-stream.collector");
const symbolStore = require("../utils/symbol-store");
const { shouldRunJob } = require("../utils/market-time");

/**
 * Job thu thập giá cổ phiếu định kỳ
 */
const startStockPriceJob = () => {
  logger.info(`📅 Stock Price Job đã được lập lịch: ${config.cron.stockPrice}`);

  cron.schedule(config.cron.stockPrice, async () => {
    try {
      if (!await shouldRunJob()) {
        logger.debug("⏸️ Ngoài giờ giao dịch, bỏ qua job thu thập giá cổ phiếu");
        return;
      }

      // REST chỉ còn là dự phòng: bỏ qua mã đang có dữ liệu streaming (mất kết nối thì mọi mã đều "cũ")
      const watchlist = symbolStore.getSymbols();
      const symbols = watchlist.filter((s) => !ssiStream.isFresh(s));
      if (watchlist.length > 0 && symbols.length === 0) {
        logger.debug("⏸️ Mọi mã watchlist đều có dữ liệu streaming, bỏ qua REST");
        return;
      }

      logger.info(`🚀 Bắt đầu job thu thập giá cổ phiếu (REST, ${symbols.length}/${watchlist.length} mã)...`);
      await ssiCollector.fetchPrices(symbols);

      logger.info("✅ Job thu thập giá cổ phiếu hoàn thành");
    } catch (error) {
      logger.error("❌ Lỗi khi chạy Stock Price Job:", error.message);
    }
  }, {
    timezone: config.trading.timezone,
  });
};

module.exports = {
  startStockPriceJob,
};