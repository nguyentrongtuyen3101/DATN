const rabbitmqPublisher = require("./rabbitmq.publisher");
const logger = require("../utils/logger");

/**
 * Symbol Publisher - đóng gói việc publish danh sách symbol để Backend Core đồng bộ.
 * @param {Array<{ticker, name, assetType, exchange}>} symbols
 * @param {string} source - "ssi" hoặc "binance", để Backend Core biết nguồn gốc
 * @param {{assetType: string, complete: boolean}} scope - complete = true nghĩa là symbols là danh sách
 *   ĐẦY ĐỦ hiện tại của assetType -> backend ngừng theo dõi các mã cùng loại không còn trong danh sách.
 *   Chỉ đặt true khi chắc chắn lấy đủ dữ liệu nguồn.
 * @returns {Promise<boolean>} true nếu đã gửi lên RabbitMQ
 */
const publishSymbolList = async (symbols, source, { assetType, complete = false }) => {
  try {
    const payload = {
      symbols,
      source,
      assetType,
      complete,
      publishedAt: new Date().toISOString(),
    };

    await rabbitmqPublisher.publishSymbols(payload);
    logger.info(
      `✅ Đã publish ${symbols.length} symbol ${source}/${assetType}${complete ? " (danh sách đầy đủ)" : ""} để đồng bộ`
    );
    return true;
  } catch (error) {
    logger.error(`❌ Failed to publish symbol list (nguồn: ${source}):`, error.message);
    // Không throw - lỗi publish symbol không nên làm crash job chính
    return false;
  }
};

module.exports = { publishSymbolList };
