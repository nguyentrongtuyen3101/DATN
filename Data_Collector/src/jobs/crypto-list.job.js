const axios = require("axios");
const cron = require("node-cron");
const config = require("../config");
const binanceConfig = require("../config/binance-api");
const logger = require("../utils/logger");
const retry = require("../utils/retry");
const symbolStore = require("../utils/symbol-store");
const symbolPublisher = require("../publishers/symbol.publisher");
const binanceCollector = require("../collectors/binance.collector");

const api = axios.create({ baseURL: binanceConfig.restBaseUrl, timeout: 15000 });
// Lấy danh mục lỗi lúc khởi động -> thử lại sau khoảng này
const RETRY_INTERVAL_MS = 5 * 60 * 1000;

/** Mọi cặp spot đang giao dịch định giá bằng USDT (trừ stablecoin) - danh mục crypto. */
const fetchTradingPairs = async () => {
  const data = await retry(
    async () =>
      (await api.get("/api/v3/exchangeInfo", {
        params: { permissions: "SPOT", symbolStatus: "TRADING" },
      })).data,
    { operation: "Binance-exchangeInfo" }
  );

  const excluded = new Set(binanceConfig.excludedBaseAssets);
  return (data?.symbols || [])
    .filter(
      (s) =>
        s.status === "TRADING" &&
        s.quoteAsset === binanceConfig.quoteAsset &&
        !excluded.has(s.baseAsset)
    )
    .map((s) => ({
      ticker: s.symbol,
      // exchangeInfo không có tên đầy đủ (Bitcoin...) -> hiển thị theo cặp giao dịch
      name: `${s.baseAsset}/${s.quoteAsset}`,
      assetType: "crypto",
      exchange: "binance",
    }));
};

/** Khối lượng giao dịch 24h (tính bằng đồng định giá) của mọi cặp - 1 request cho cả sàn. */
const fetchQuoteVolumes = async () => {
  const data = await retry(
    async () => (await api.get("/api/v3/ticker/24hr", { params: { type: "MINI" } })).data,
    { operation: "Binance-ticker24hr" }
  );
  return new Map((data || []).map((t) => [t.symbol, parseFloat(t.quoteVolume) || 0]));
};

/**
 * Xếp hạng theo khối lượng 24h: Map cặp -> hạng (1 = giao dịch nhiều nhất). Hàm thuần.
 * @param {string[]} candidates
 * @param {Map<string, number>} volumes
 * @returns {Map<string, number>}
 */
const rankByVolume = (candidates, volumes) =>
  new Map(
    [...candidates]
      .sort((a, b) => (volumes.get(b) || 0) - (volumes.get(a) || 0) || a.localeCompare(b))
      .map((ticker, i) => [ticker, i + 1])
  );

/**
 * Chọn watchlist = top `top` theo khối lượng 24h, có "giữ chỗ": coin đang theo dõi được giữ lại nếu
 * vẫn trong top (top x stickyFactor), phần còn trống lấp bằng coin có khối lượng cao nhất.
 * Hàm thuần (không gọi mạng) để dễ kiểm tra.
 * @param {string[]} candidates cặp đủ điều kiện (đang giao dịch)
 * @param {Map<string, number>} volumes khối lượng 24h theo cặp
 * @param {string[]} previous watchlist hiện tại
 * @returns {string[]} watchlist mới, xếp theo khối lượng giảm dần
 */
const selectWatchlist = (candidates, volumes, previous, top, stickyFactor) => {
  const rank = rankByVolume(candidates, volumes);
  const ranked = [...rank.keys()];
  const byRank = (a, b) => rank.get(a) - rank.get(b);

  const kept = previous
    .filter((ticker) => rank.has(ticker) && rank.get(ticker) <= top * stickyFactor)
    .sort(byRank)
    .slice(0, top);

  const result = new Set(kept);
  for (const ticker of ranked) {
    if (result.size >= top) break;
    result.add(ticker);
  }
  return [...result].sort(byRank);
};

/**
 * Đồng bộ danh mục crypto (gửi Backend Core, kèm cờ tracked cho watchlist) và cập nhật luồng giá
 * real-time. Trả về true nếu đã có watchlist để lấy giá.
 */
const runCryptoListJob = async () => {
  logger.info("🪙 Đang cập nhật danh mục crypto từ Binance...");

  let pairs;
  try {
    pairs = await fetchTradingPairs();
    if (pairs.length === 0) throw new Error("exchangeInfo không trả về cặp nào");
  } catch (error) {
    logger.warn(`⚠️ Không lấy được danh mục crypto: ${error.message}`);
    return false;
  }

  const previous = symbolStore.getCryptoSymbols();
  const candidates = pairs.map((p) => p.ticker);
  let watchlist = previous;
  let rank = new Map(); // không lấy được khối lượng -> không gửi hạng, backend giữ hạng cũ
  try {
    const volumes = await fetchQuoteVolumes();
    rank = rankByVolume(candidates, volumes);
    watchlist = selectWatchlist(
      candidates,
      volumes,
      previous,
      binanceConfig.watchlistTop,
      binanceConfig.watchlistStickyFactor
    );
  } catch (error) {
    // Không xếp hạng được -> giữ watchlist cũ, vẫn đồng bộ danh mục
    logger.warn(`⚠️ Không lấy được khối lượng 24h, giữ watchlist cũ: ${error.message}`);
  }

  const tracked = new Set(watchlist);
  const published = await symbolPublisher.publishSymbolList(
    // rank: hạng khối lượng 24h, trang chủ dùng để chọn top coin hiển thị (độc lập với số cặp lấy giá)
    pairs.map((p) => ({ ...p, tracked: tracked.has(p.ticker), rank: rank.get(p.ticker) })),
    "binance",
    // exchangeInfo trả toàn bộ sàn trong 1 lần -> danh sách đầy đủ, cặp bị Binance gỡ sẽ bị ngừng
    { assetType: "crypto", complete: true }
  );
  // Chưa đăng ký được với backend thì chưa lấy giá (tick của mã chưa đăng ký sẽ vào DLQ)
  if (!published || watchlist.length === 0) return false;

  const added = watchlist.filter((t) => !previous.includes(t));
  const removed = previous.filter((t) => !tracked.has(t));
  logger.info(
    `🎯 Watchlist crypto top ${binanceConfig.watchlistTop}: ${watchlist.length} cặp, dẫn đầu ${watchlist.slice(0, 10).join(", ")}` +
      (previous.length ? ` (thêm: ${shortList(added)}; bỏ: ${shortList(removed)})` : "")
  );

  symbolStore.setCryptoSymbols(watchlist);
  binanceCollector.setSymbols(watchlist);
  return true;
};

/** Rút gọn danh sách dài khi ghi log: "A, B, … (+480)". */
const shortList = (list, max = 10) =>
  list.length === 0 ? "-" : list.slice(0, max).join(", ") + (list.length > max ? `, … (+${list.length - max})` : "");

/** Chạy lần đầu lúc khởi động; lỗi thì tự thử lại mỗi RETRY_INTERVAL_MS tới khi có watchlist. */
const runCryptoListJobWithRetry = async () => {
  const ok = await runCryptoListJob();
  if (!ok) {
    logger.warn(`⚠️ Danh mục crypto chưa sẵn sàng, thử lại sau ${RETRY_INTERVAL_MS / 60000} phút`);
    setTimeout(() => void runCryptoListJobWithRetry(), RETRY_INTERVAL_MS).unref();
  }
  return ok;
};

const startCryptoListJob = () => {
  if (!config.cron.cryptoList) {
    logger.warn("⚠️ CRON_CRYPTO_LIST chưa được cấu hình trong .env, watchlist crypto chỉ cập nhật lúc khởi động");
    return;
  }

  cron.schedule(config.cron.cryptoList, runCryptoListJob, { timezone: config.trading.timezone });
  logger.info(`📅 Crypto List Job đã được lập lịch: ${config.cron.cryptoList}`);
};

module.exports = {
  startCryptoListJob,
  runCryptoListJob,
  runCryptoListJobWithRetry,
  selectWatchlist,
  rankByVolume,
};
