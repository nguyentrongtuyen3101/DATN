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

// Winston bỏ qua tham số string thứ 2 trở đi khi message không có %s,
// nên logger.error("Lỗi:", err.message) sẽ mất err.message -> tự ghép tất cả tham số thành 1 message.
const formatArg = (arg) => {
  if (arg instanceof Error) return arg.stack || arg.message;
  if (arg !== null && typeof arg === "object") {
    try {
      return JSON.stringify(arg);
    } catch {
      return String(arg);
    }
  }
  return String(arg);
};

["error", "warn", "info", "debug"].forEach((level) => {
  logger[level] = (...args) => logger.log({ level, message: args.map(formatArg).join(" ") });
});

logger.success = (...args) => logger.info(...args);

module.exports = logger;