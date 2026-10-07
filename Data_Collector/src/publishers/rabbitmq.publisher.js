const amqp = require("amqplib");
const logger = require("../utils/logger");
const config = require("../config");

let connection;
let channel;
let reconnecting = false;

const connectRabbitMQ = async () => {
  if (reconnecting) return;
  reconnecting = true;

  let attempts = 0;
  const maxAttempts = config.rabbitmq.maxReconnectAttempts;

  while (attempts < maxAttempts) {
    try {
      connection = await amqp.connect(config.rabbitmq.url);
      channel = await connection.createChannel();

      await channel.assertExchange(
        config.rabbitmq.exchangePrices,
        config.rabbitmq.exchangeType,
        { durable: true }
      );

      await channel.assertExchange(
        config.rabbitmq.exchangeSymbols,
        config.rabbitmq.exchangeType,
        { durable: true }
      );

      await channel.assertQueue(config.rabbitmq.queueProcessor, { durable: true });
      await channel.assertQueue(config.rabbitmq.queueML, { durable: true });
      await channel.assertQueue(config.rabbitmq.queueSymbolSync, { durable: true });

      await channel.bindQueue(config.rabbitmq.queueProcessor, config.rabbitmq.exchangePrices, "");
      await channel.bindQueue(config.rabbitmq.queueML, config.rabbitmq.exchangePrices, "");
      await channel.bindQueue(config.rabbitmq.queueSymbolSync, config.rabbitmq.exchangeSymbols, "");

      await channel.prefetch(config.rabbitmq.prefetch);

      logger.info("✅ Connected to RabbitMQ successfully");
      reconnecting = false;
      return channel;
    } catch (error) {
      attempts++;
      logger.error(`❌ RabbitMQ connection failed (attempt ${attempts}/${maxAttempts}): ${error.message}`);

      if (attempts < maxAttempts) {
        await new Promise(resolve => setTimeout(resolve, config.rabbitmq.reconnectDelay));
      } else {
        reconnecting = false;
        throw error;
      }
    }
  }
};

const publishPrice = async (priceData) => {
  if (!channel) {
    logger.warn("RabbitMQ channel not ready, attempting to reconnect...");
    await connectRabbitMQ();
  }

  try {
    const message = Buffer.from(JSON.stringify(priceData));
    const published = channel.publish(config.rabbitmq.exchangePrices, "", message, { persistent: true });

    if (published) {
      logger.debug(`📤 Published price for ${priceData.symbol} | ${priceData.price}`);
    } else {
      logger.warn(`⚠️ Message for ${priceData.symbol} was not published (backpressure)`);
    }

    return published;
  } catch (error) {
    logger.error(`❌ Failed to publish price for ${priceData.symbol}:`, error.message);
    throw error;
  }
};

const publishSymbols = async (payload) => {
  if (!channel) {
    logger.warn("RabbitMQ channel not ready, attempting to reconnect...");
    await connectRabbitMQ();
  }

  try {
    const message = Buffer.from(JSON.stringify(payload));
    const published = channel.publish(config.rabbitmq.exchangeSymbols, "", message, { persistent: true });

    if (published) {
      logger.debug(`📤 Published ${payload.symbols.length} symbols (source: ${payload.source})`);
    } else {
      logger.warn("⚠️ Symbol list message was not published (backpressure)");
    }

    return published;
  } catch (error) {
    logger.error("❌ Failed to publish symbol list:", error.message);
    throw error;
  }
};

const closeConnection = async () => {
  try {
    if (channel) await channel.close();
    if (connection) await connection.close();
    logger.info("RabbitMQ connection closed");
  } catch (error) {
    logger.error("Error closing RabbitMQ connection:", error.message);
  }
};

module.exports = {
  connectRabbitMQ,
  publishPrice,
  publishSymbols,
  closeConnection,
};
