const express = require("express");
const router = express.Router();
const logger = require("../utils/logger");
const config = require("../config");
const { isTradingTime, isTradingDay, getCurrentTime } = require("../utils/market-time");
const { isConnected } = require("../publishers/rabbitmq.publisher");
const ssiStream = require("../collectors/ssi-stream.collector");
const binanceCollector = require("../collectors/binance.collector");

/**
 * Health Check Route
 * Dùng để kiểm tra service đang chạy tốt không
 */
router.get("/", async (req, res) => {
  const health = {
    status: "UP",
    service: config.app.name,
    environment: config.app.env,
    uptime: process.uptime(),
    timestamp: new Date().toISOString(),
    memory: {
      rss: (process.memoryUsage().rss / 1024 / 1024).toFixed(2) + " MB",
      heapTotal: (process.memoryUsage().heapTotal / 1024 / 1024).toFixed(2) + " MB",
      heapUsed: (process.memoryUsage().heapUsed / 1024 / 1024).toFixed(2) + " MB",
    },
    market: {
      isTradingDay: isTradingDay(),
      isTradingTime: isTradingTime(),
      currentTime: getCurrentTime(),
      timezone: config.trading.timezone
    },
    rabbitmq: {
      connected: isConnected(),
      exchange: config.rabbitmq.exchangePrices
    },
    ssiStream: {
      enabled: config.ssi.streamEnabled,
      connected: ssiStream.isConnected(),
    },
    binance: {
      connected: binanceCollector.isConnected(),
      symbols: binanceCollector.symbols.length,
      lastMessageAt: binanceCollector.lastMessageAt ? new Date(binanceCollector.lastMessageAt).toISOString() : null,
    }
  };

  logger.debug("Health check requested");
  res.status(200).json(health);
});

/**
 * Liveness Probe (dùng cho Kubernetes)
 */
router.get("/live", (req, res) => {
  res.status(200).json({ status: "alive" });
});

/**
 * Readiness Probe (dùng cho Kubernetes)
 */
router.get("/ready", (req, res) => {
  if (isConnected()) {
    res.status(200).json({ status: "ready" });
  } else {
    res.status(503).json({ status: "not ready", reason: "RabbitMQ not connected" });
  }
});

module.exports = router;