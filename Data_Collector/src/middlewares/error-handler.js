const logger = require("../utils/logger");

/**
 * Global Error Handler Middleware
 */
const errorHandler = (err, req, res, next) => {
  const statusCode = err.statusCode || 500;
  const errorMessage = err.message || "Internal Server Error";

  // Log lỗi chi tiết
  logger.error(`❌ [${req.method}] ${req.path} - ${statusCode}: ${errorMessage}`);
  
  if (err.stack && process.env.NODE_ENV === "development") {
    logger.error("Stack trace:", err.stack);
  }

  // Response cho client
  res.status(statusCode).json({
    success: false,
    error: {
      message: errorMessage,
      status: statusCode,
      timestamp: new Date().toISOString(),
      path: req.path,
      // Không trả stack trace cho production
      ...(process.env.NODE_ENV === "development" && { stack: err.stack })
    }
  });
};

/**
 * 404 Not Found Handler
 */
const notFoundHandler = (req, res, next) => {
  const error = new Error(`Route ${req.originalUrl} not found`);
  error.statusCode = 404;
  next(error);
};

module.exports = {
  errorHandler,
  notFoundHandler
};