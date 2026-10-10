const app = require("./app");
const config = require("./config");
const logger = require("./utils/logger");
const { connectRabbitMQ } = require("./publishers/rabbitmq.publisher");
const { startStockPriceJob } = require("./jobs/stock-price.job");
const { startMarketIndexJob } = require("./jobs/market-index.job");
const { startSymbolListJob, runSymbolListJobWithRetry } = require("./jobs/symbol-list.job");
const { startCryptoListJob, runCryptoListJobWithRetry } = require("./jobs/crypto-list.job");
const binanceCollector = require("./collectors/binance.collector");
const ssiStream = require("./collectors/ssi-stream.collector");

/**
 * Khởi động Server
 */
const startServer = async () => {
  try {
    // 1. Kết nối RabbitMQ
    logger.info("🔌 Đang kết nối RabbitMQ...");
    await connectRabbitMQ();

    // 1b. Danh mục crypto từ Binance + watchlist top coin theo khối lượng 24h. Job đăng ký danh mục với
    // backend xong mới mở luồng giá real-time (tránh tick của mã chưa đăng ký); lỗi thì tự thử lại nền.
    await runCryptoListJobWithRetry();

    // 1c. Danh mục chỉ số + cổ phiếu từ SSI (lỗi thì tự thử lại nền, không chặn khởi động)
    logger.info("📋 Đang fetch danh sách symbol lần đầu...");
    await runSymbolListJobWithRetry();

    // 1d. Giá real-time mọi cổ phiếu + chỉ số HOSE qua streaming SSI (chỉ gửi mã đã đăng ký ở bước 1c;
    // danh mục chưa có thì luồng chạy nhưng chưa gửi gì, job danh mục thử lại sẽ bổ sung)
    if (config.ssi.streamEnabled) ssiStream.start();
    else logger.warn("⚠️ SSI_STREAM_ENABLED=false: cổ phiếu chỉ lấy giá watchlist bằng REST");

    // 2. Khởi động các Cron Jobs (stock, chạy theo lịch)
    logger.info("📅 Đang khởi động Cron Jobs...");
    startStockPriceJob();
    startMarketIndexJob();
    startSymbolListJob();
    startCryptoListJob();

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
      ssiStream.stop();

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
