const fs = require("fs");
const path = require("path");
const axios = require("axios");
const binanceConfig = require("../config/binance-api");
const logger = require("../utils/logger");
const { createRateLimiter } = require("../utils/rate-limiter");
const { transformBinanceKline } = require("../transformers/binance.transformer");
const pricePublisher = require("../publishers/price.publisher");
const priceValidator = require("../validators/price.validator");

/**
 * Lấy bù nến 1 phút crypto bị lỡ (mất mạng, tắt / khởi động lại collector) từ REST /api/v3/klines.
 * Luồng WebSocket chỉ có nến đang chạy nên khoảng mất kết nối sẽ trống nếu không lấy bù.
 * Backend upsert theo (mã, thời điểm mở nến) -> lấy bù trùng với dữ liệu đã có cũng không sao.
 */

const MINUTE_MS = 60 * 1000;
const KLINES_LIMIT = 1000; // tối đa của Binance / request (weight 2)

// Lần cuối nhận dữ liệu (ms), ghi ra file để lần khởi động sau biết khoảng bị lỡ trong lúc collector tắt.
// Đuôi .txt: nodemon (npm run dev) theo dõi .js/.json, ghi file .json mỗi 30s sẽ làm app khởi động lại liên tục
const STATE_FILE = path.join(__dirname, "../../data/binance-last-data-at.txt");

const api = axios.create({ baseURL: binanceConfig.restBaseUrl, timeout: 15000 });
// 10 request / giây = 1200 weight / phút, giới hạn của Binance là 6000
const limit = createRateLimiter(binanceConfig.backfillRequestIntervalMs);

const loadLastDataAt = () => {
  try {
    const lastDataAt = Number(fs.readFileSync(STATE_FILE, "utf8").trim());
    return Number.isFinite(lastDataAt) && lastDataAt > 0 ? lastDataAt : null;
  } catch {
    return null; // chưa có file (lần chạy đầu) / file hỏng
  }
};

const saveLastDataAt = (lastDataAt) => {
  try {
    fs.mkdirSync(path.dirname(STATE_FILE), { recursive: true });
    fs.writeFileSync(STATE_FILE, String(lastDataAt));
  } catch (error) {
    logger.warn(`⚠️ [Binance] Không ghi được ${STATE_FILE}: ${error.message}`);
  }
};

/**
 * Khoảng cần lấy bù: từ đầu phút của lần cuối nhận dữ liệu (nến đó có thể chưa nhận bản chốt) tới now,
 * giới hạn maxMs gần nhất. null nếu không có mốc hoặc khoảng hở quá ngắn (luồng WebSocket đã đủ).
 */
const backfillWindow = (lastDataAt, now, maxMs, minGapMs = 2 * MINUTE_MS) => {
  if (!lastDataAt || now - lastDataAt < minGapMs) return null;
  const from = Math.max(Math.floor(lastDataAt / MINUTE_MS) * MINUTE_MS, now - maxMs);
  return { from, to: now };
};

/** 1 dòng của /api/v3/klines -> dữ liệu giá cùng shape với luồng WebSocket (đi qua cùng transformer). */
const klineRowToPrice = (symbol, row) =>
  transformBinanceKline({
    k: {
      s: symbol, t: row[0], o: row[1], h: row[2], l: row[3], c: row[4], v: row[5],
      q: row[7], n: row[8], x: true,
    },
  });

/** Nến 1 phút đã đóng của 1 cặp trong [from, to), lấy nhiều trang nếu quá 1000 nến. */
const fetchClosedKlines = async (symbol, from, to) => {
  const rows = [];
  let start = from;
  while (start < to) {
    await limit();
    const { data } = await api.get("/api/v3/klines", {
      params: { symbol, interval: "1m", startTime: start, endTime: to - 1, limit: KLINES_LIMIT },
    });
    if (!Array.isArray(data) || data.length === 0) break;
    rows.push(...data);
    if (data.length < KLINES_LIMIT) break;
    start = data[data.length - 1][0] + MINUTE_MS;
  }
  // Nến chưa đóng (đang chạy) để luồng WebSocket gửi
  return rows.filter((row) => row[6] < Date.now());
};

/**
 * Lấy bù cho các cặp trong khoảng window và publish như dữ liệu WebSocket.
 * @param {string[]} pairs vd ["BTCUSDT"]
 */
const backfill = async (pairs, { from, to }) => {
  const startedAt = Date.now();
  const minutes = Math.round((to - from) / MINUTE_MS);
  logger.info(
    `📥 [Binance] Lấy bù ${minutes} phút (${new Date(from).toISOString()} -> ${new Date(to).toISOString()}) ` +
    `cho ${pairs.length} cặp`
  );

  let published = 0;
  let failed = 0;
  for (const pair of pairs) {
    try {
      const rows = await fetchClosedKlines(pair, from, to);
      for (const row of rows) {
        const priceData = klineRowToPrice(pair, row);
        if (!priceValidator.validate(priceData)) continue;
        await pricePublisher.publishPrice(priceData);
        published++;
      }
    } catch (error) {
      failed++;
      logger.warn(`⚠️ [Binance] Lấy bù ${pair} lỗi: ${error.response?.status || ""} ${error.message}`);
    }
  }

  logger.info(
    `✅ [Binance] Lấy bù xong: ${published} nến, ${failed} cặp lỗi, ${Math.round((Date.now() - startedAt) / 1000)}s`
  );
  return { published, failed };
};

module.exports = { backfill, backfillWindow, klineRowToPrice, loadLastDataAt, saveLastDataAt };
