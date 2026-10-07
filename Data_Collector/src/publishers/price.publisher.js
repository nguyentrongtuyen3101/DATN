const rabbitmqPublisher = require("./rabbitmq.publisher");
const logger = require("../utils/logger");

/**
 * Price Publisher - Wrapper để publish dữ liệu giá
 * Có thể mở rộng sau này (ví dụ: thêm validation, batching, metrics...)
 */
const publishPrice = async (priceData) => {
  try {
    // Chuẩn bị dữ liệu trước khi publish
    const enrichedData = {
      ...priceData,
      recorded_at: priceData.timestamp || new Date().toISOString(),
      app_name: require("../config").app.name,
      published_at: new Date().toISOString(),
    };

    // Publish qua RabbitMQ
    await rabbitmqPublisher.publishPrice(enrichedData);

    return true;
  } catch (error) {
    logger.error(`Failed to publish price for ${priceData.symbol}:`, error.message);
    throw error;
  }
};

/**
 * Publish nhiều giá cùng lúc (batch)
 */
const publishPrices = async (priceDataList) => {
  const results = await Promise.allSettled(
    priceDataList.map(data => publishPrice(data))
  );

  const successCount = results.filter(r => r.status === "fulfilled").length;
  logger.info(`Batch publish completed: ${successCount}/${priceDataList.length} successful`);
};

module.exports = {
  publishPrice,
  publishPrices,
};