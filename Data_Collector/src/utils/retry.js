const logger = require("./logger");
const config = require("../config");

/**
 * Retry utility với exponential backoff
 * @param {Function} fn - Hàm cần retry
 * @param {Object} options
 */
const retry = async (fn, options = {}) => {
  const maxAttempts = options.maxAttempts || config.retry.maxAttempts;
  let lastError;

  for (let attempt = 1; attempt <= maxAttempts; attempt++) {
    try {
      return await fn();
    } catch (error) {
      lastError = error;
      
      logger.warn(`Attempt ${attempt}/${maxAttempts} failed for ${options.operation || "operation"}: ${error.message}`);

      if (attempt === maxAttempts) break;

      // Exponential backoff
      const delay = Math.min(
        config.retry.initialDelay * Math.pow(2, attempt - 1),
        config.retry.maxDelay
      );

      await new Promise(resolve => setTimeout(resolve, delay));
    }
  }

  logger.error(`All ${maxAttempts} attempts failed for ${options.operation || "operation"}`);
  throw lastError;
};

module.exports = retry;