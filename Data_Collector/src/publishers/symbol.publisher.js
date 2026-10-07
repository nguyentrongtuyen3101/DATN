const rabbitmqPublisher = require("./rabbitmq.publisher");
const logger = require("../utils/logger");

/**
 * Symbol Publisher - đóng gói việc publish danh sách symbol để Backend Core đồng bộ.
 * @param {Array<{ticker, name, assetType, exchange}>} symbols
 * @param {string} source - "ssi" hoặc "binance", để Backend Core biết nguồn gốc
 */
const publishSymbolList = async (symbols, source) => {
  try {
    const payload = {
      symbols,
      source,
      publishedAt: new Date().toISOString(),
    };

    await rabbitmqPublisher.publishSymbols(payload);
    logger.info(`✅ Đã publish ${symbols.length} symbol (nguồn: ${source}) để đồng bộ`);
    return true;
  } catch (error) {
    logger.error(`❌ Failed to publish symbol list (nguồn: ${source}):`, error.message);
    // Không throw - lỗi publish symbol không nên làm crash job chính
    return false;
  }
};

module.exports = { publishSymbolList };
