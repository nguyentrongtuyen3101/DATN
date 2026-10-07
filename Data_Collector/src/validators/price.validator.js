const logger = require("../utils/logger");

/**
 * Price Validator - Kiểm tra tính hợp lệ của dữ liệu giá
 */
class PriceValidator {
  /**
   * Validate dữ liệu giá trước khi publish
   * @param {Object} priceData 
   * @returns {boolean}
   */
  validate(priceData) {
    try {
      if (!priceData) {
        logger.warn("❌ Price data is null or undefined");
        return false;
      }

      const errors = [];

      // 1. Kiểm tra symbol
      if (!priceData.symbol || typeof priceData.symbol !== "string" || priceData.symbol.trim() === "") {
        errors.push("Symbol is required and must be a non-empty string");
      }

      // 2. Kiểm tra price
      if (typeof priceData.price !== "number" || isNaN(priceData.price) || priceData.price <= 0) {
        errors.push(`Invalid price: ${priceData.price}`);
      }

      // 3. Kiểm tra volume (có thể = 0 ở một số trường hợp)
      if (typeof priceData.volume === "number" && priceData.volume < 0) {
        errors.push(`Invalid volume: ${priceData.volume}`);
      }

      // 4. Kiểm tra các trường OHLC
      const ohlcFields = ["open", "high", "low", "close"];
      ohlcFields.forEach(field => {
        const value = priceData[field];
        if (typeof value === "number" && (isNaN(value) || value < 0)) {
          errors.push(`Invalid ${field} price: ${value}`);
        }
      });

      // 5. Kiểm tra timestamp
      if (!priceData.timestamp && !priceData.recorded_at) {
        errors.push("Timestamp or recorded_at is required");
      }

      // 6. Kiểm tra source
      const validSources = ["ssi", "cafef", "vndirect", "binance", "yahoo"];
      if (priceData.source && !validSources.includes(priceData.source)) {
        logger.warn(`⚠️ Unknown source: ${priceData.source}`);
      }

      if (errors.length > 0) {
        logger.warn(`❌ Validation failed for ${priceData.symbol}: ${errors.join(", ")}`);
        return false;
      }

      // Validation nâng cao: High >= Low, High >= Price, Low <= Price
      if (priceData.high && priceData.low) {
        if (priceData.high < priceData.low) {
          logger.warn(`⚠️ Invalid OHLC for ${priceData.symbol}: High < Low`);
          return false;
        }
      }

      if (priceData.high && priceData.price && priceData.high < priceData.price) {
        logger.warn(`⚠️ Price higher than High for ${priceData.symbol}`);
        // Không reject, chỉ warn (có thể do data delay)
      }

      logger.debug(`✅ Validation passed for ${priceData.symbol}`);
      return true;

    } catch (error) {
      logger.error(`Validator error for ${priceData?.symbol}:`, error.message);
      return false;
    }
  }

  /**
   * Validate nhiều price data cùng lúc
   * @param {Array} priceDataList 
   * @returns {Array} Danh sách data hợp lệ
   */
  validateBatch(priceDataList) {
    return priceDataList.filter(data => this.validate(data));
  }
}

module.exports = new PriceValidator();