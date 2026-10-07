const app = require("./app");
const config = require("./config");
const logger = require("./utils/logger");
const { connectRabbitMQ } = require("./publishers/rabbitmq.publisher");
const { startStockPriceJob } = require("./jobs/stock-price.job");
const { startMarketIndexJob } = require("./jobs/market-index.job");
const { startSymbolListJob, runSymbolListJob } = require("./jobs/symbol-list.job");
const binanceCollector = require("./collectors/binance.collector");
const symbolPublisher = require("./publishers/symbol.publisher");
const binanceApiConfig = require("./config/binance-api");

/**
 * Khởi động Server
 */
const startServer = async () => {
  try {
    // 1. Kết nối RabbitMQ
    logger.info("🔌 Đang kết nối RabbitMQ...");
    await connectRabbitMQ();

    logger.info("📋 Đang fetch danh sách symbol lần đầu...");
    await runSymbolListJob();

    // 1b. Đồng bộ danh sách symbol crypto (chỉ 1 lần lúc khởi động,
    // vì danh sách coin theo dõi ít khi đổi, khác với stock cần cron riêng)
    logger.info("🪙 Đang đồng bộ danh sách symbol crypto...");
    const cryptoSymbols = binanceApiConfig.symbols.map((s) => ({
      ticker: s.toUpperCase(),
      name: s.toUpperCase(),
      assetType: "crypto",
      exchange: "binance",
    }));
    await symbolPublisher.publishSymbolList(cryptoSymbols, "binance");

    // 2. Khởi động các Cron Jobs (stock, chạy theo lịch)
    logger.info("📅 Đang khởi động Cron Jobs...");
    startStockPriceJob();
    startMarketIndexJob();
    startSymbolListJob();

    // 2b. Khởi động Binance Collector (crypto, kết nối liên tục - chạy 1 lần, không phải cron)
    logger.info("🪙 Đang khởi động Binance WebSocket Collector...");
    binanceCollector.start();

    // 3. Khởi động Express Server
    const server = app.listen(config.app.port, () => {
      logger.success(`🚀 ${config.app.name} đang chạy tại port ${config.app.port}`);
      logger.info(`🌍 Environment: ${config.app.env}`);
      logger.info(`⏰ Trading Timezone: ${config.trading.timezone}`);
    });

    // Graceful Shutdown
    const gracefulShutdown = async () => {
      logger.info("🛑 Bắt đầu graceful shutdown...");

      binanceCollector.stop();

      server.close(() => {
        logger.info("HTTP server closed");
      });

      const { closeConnection } = require("./publishers/rabbitmq.publisher");
      await closeConnection();

      logger.info("✅ Data Collector Service đã dừng thành công");
      process.exit(0);
    };

    process.on("SIGTERM", gracefulShutdown);
    process.on("SIGINT", gracefulShutdown);

  } catch (error) {
    logger.error("❌ Không thể khởi động server:", error.message);
    process.exit(1);
  }
};

startServer();

module.exports = { startServer };
