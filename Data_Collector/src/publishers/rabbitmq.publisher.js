const amqp = require("amqplib");
const logger = require("../utils/logger");
const config = require("../config");

let connection;
let channel;
let reconnecting = false;

/**
 * Khai báo exchange/queue. Tham số PHẢI khớp backend_core (internal/infrastructure/rabbitmq.go),
 * lệch 1 tham số là RabbitMQ trả PRECONDITION_FAILED.
 *
 *   raw-prices     (fanout) -> data-processor-queue, ml-service-queue
 *   symbol-updates (fanout) -> symbol-sync-queue
 *   Queue backend đọc có <queue>.dlq, nhận message bị Nack qua exchange dlx (direct, routing key = tên queue).
 *   ml-service-queue chưa có service đọc: không DLQ, giới hạn TTL + số lượng message.
 */
const assertTopology = async (ch) => {
  const { exchangePrices, exchangeSymbols, exchangeType, dlx } = config.rabbitmq;

  await ch.assertExchange(exchangePrices, exchangeType, { durable: true });
  await ch.assertExchange(exchangeSymbols, exchangeType, { durable: true });
  await ch.assertExchange(dlx, "direct", { durable: true });

  const bindings = [
    { queue: config.rabbitmq.queueProcessor, exchange: exchangePrices, deadLetter: true },
    {
      queue: config.rabbitmq.queueML,
      exchange: exchangePrices,
      // Chưa có ML service đọc -> giới hạn tuổi + số lượng để queue không phình vô hạn; quá hạn / tràn thì
      // RabbitMQ bỏ message cũ nhất. Không gắn DLX: message bị bỏ sẽ dead-letter sang DLQ (không giới hạn)
      // -> chỉ dời chỗ phình. Khi có ML service thật thì gắn lại DLX (phải xoá queue cũ để đổi tham số).
      deadLetter: false,
      extraArgs: {
        "x-message-ttl": config.rabbitmq.mlQueueTtlMs,
        "x-max-length": config.rabbitmq.mlQueueMaxLength,
      },
    },
    { queue: config.rabbitmq.queueSymbolSync, exchange: exchangeSymbols, deadLetter: true },
  ];

  for (const { queue, exchange, deadLetter, extraArgs } of bindings) {
    const args = { ...extraArgs };
    if (deadLetter) {
      const dlq = `${queue}.dlq`;
      await ch.assertQueue(dlq, { durable: true });
      await ch.bindQueue(dlq, dlx, queue);
      args["x-dead-letter-exchange"] = dlx;
      args["x-dead-letter-routing-key"] = queue;
    }

    // Đổi tham số của queue đã tồn tại -> RabbitMQ trả PRECONDITION_FAILED: phải xoá queue cũ 1 lần
    await ch.assertQueue(queue, { durable: true, arguments: args });
    await ch.bindQueue(queue, exchange, "");
  }
};

const resetConnection = () => {
  channel = null;
  connection = null;
};

const connectRabbitMQ = async () => {
  if (reconnecting) return;
  reconnecting = true;

  let attempts = 0;
  const maxAttempts = config.rabbitmq.maxReconnectAttempts;

  while (attempts < maxAttempts) {
    try {
      connection = await amqp.connect(config.rabbitmq.url);
      // Mất kết nối giữa chừng -> xoá channel cũ, lần publish sau sẽ tự reconnect
      connection.on("error", (err) => logger.error("❌ RabbitMQ connection error:", err.message));
      connection.on("close", () => {
        logger.warn("⚠️ RabbitMQ connection closed");
        resetConnection();
      });

      channel = await connection.createChannel();
      channel.on("error", (err) => logger.error("❌ RabbitMQ channel error:", err.message));
      channel.on("close", () => {
        channel = null;
      });

      await assertTopology(channel);

      await channel.prefetch(config.rabbitmq.prefetch);

      logger.info("✅ Connected to RabbitMQ successfully");
      reconnecting = false;
      return channel;
    } catch (error) {
      attempts++;
      if (connection) await connection.close().catch(() => {});
      resetConnection();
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
    if (!channel) throw new Error("RabbitMQ channel chưa sẵn sàng (đang reconnect)");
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
    if (!channel) throw new Error("RabbitMQ channel chưa sẵn sàng (đang reconnect)");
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
    resetConnection();
    logger.info("RabbitMQ connection closed");
  } catch (error) {
    logger.error("Error closing RabbitMQ connection:", error.message);
  }
};

const isConnected = () => !!channel;

module.exports = {
  connectRabbitMQ,
  isConnected,
  publishPrice,
  publishSymbols,
  closeConnection,
};
