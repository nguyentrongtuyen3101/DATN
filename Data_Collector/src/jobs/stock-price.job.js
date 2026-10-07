const cron = require("node-cron");
const config = require("../config");
const logger = require("../utils/logger");
const ssiCollector = require("../collectors/ssi.collector");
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

      logger.info("🚀 Bắt đầu job thu thập giá cổ phiếu...");

      // Ưu tiên SSI, tự động fallback sang CAFEF nếu cần
      await ssiCollector.fetchPrices();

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