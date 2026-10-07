const winston = require("winston");

// Đọc trực tiếp từ .env thay vì require config (tránh circular dependency)
const env = process.env.NODE_ENV || "development";
const logLevel = process.env.LOG_LEVEL || (env === "production" ? "info" : "debug");

const logger = winston.createLogger({
  level: logLevel,
  format: winston.format.combine(
    winston.format.timestamp({ format: "YYYY-MM-DD HH:mm:ss" }),
    winston.format.errors({ stack: true }),
    winston.format.splat(),
    winston.format.printf(({ timestamp, level, message, stack }) => {
      return `${timestamp} [${level.toUpperCase()}] ${message} ${stack ? "\n" + stack : ""}`;
    })
  ),
  transports: [
    new winston.transports.Console({
      format: winston.format.combine(
        winston.format.colorize(),
        winston.format.printf(({ timestamp, level, message, stack }) => {
          return `${timestamp} [${level}] ${message} ${stack ? "\n" + stack : ""}`;
        })
      )
    })
  ]
});

// Helper methods
logger.success = (message) => logger.info(`✅ ${message}`);
logger.warn = (message) => logger.log({ level: "warn", message: `⚠️ ${message}` });

module.exports = logger;