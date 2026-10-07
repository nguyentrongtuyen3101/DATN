const express = require("express");
const cors = require("cors");
const helmet = require("helmet");
const config = require("./config");
const logger = require("./utils/logger");
const { errorHandler, notFoundHandler } = require("./middlewares/error-handler");
const healthRoute = require("./routes/health.route");

// Khởi tạo Express app
const app = express();

// ======================
// MIDDLEWARES
// ======================
app.use(helmet());                    // Bảo mật HTTP headers
app.use(cors());                      // Cho phép CORS
app.use(express.json());              // Parse JSON body
app.use(express.urlencoded({ extended: true }));

// ======================
// ROUTES
// ======================
app.use("/health", healthRoute);

// API Versioning (có thể mở rộng sau)
app.use("/api/v1", (req, res, next) => {
  res.status(200).json({
    message: "Data Collector API v1 is running",
    service: config.app.name
  });
});

// ======================
// ERROR HANDLING
// ======================
app.use(notFoundHandler);     // 404 handler
app.use(errorHandler);        // Global error handler

// ======================
// GRACEFUL SHUTDOWN
// ======================
process.on("SIGTERM", () => {
  logger.info("📴 Received SIGTERM. Shutting down gracefully...");
  process.exit(0);
});

process.on("SIGINT", () => {
  logger.info("📴 Received SIGINT. Shutting down gracefully...");
  process.exit(0);
});

logger.info(`🚀 ${config.app.name} App initialized successfully`);
module.exports = app;