const cron = require("node-cron");
const config = require("../config");
const logger = require("../utils/logger");
const retry = require("../utils/retry");
const symbolStore = require("../utils/symbol-store");
const symbolPublisher = require("../publishers/symbol.publisher");
const { createSsiApi } = require("../auth/ssi.auth");

const api = createSsiApi();

/**
 * Gọi SSI lấy toàn bộ mã CK đang niêm yết trên các sàn.
 * Trả về 2 dạng: tickers (string[], giữ nguyên cho symbolStore không đổi behavior cũ)
 * và enriched (object đầy đủ field, dùng để publish sang Backend Core).
 */
const fetchAllSymbols = async () => {
  const markets = ["HOSE", "HNX", "UPCOM"];
  let allTickers = [];
  let enrichedSymbols = [];

  for (const market of markets) {
    try {
      const data = await retry(
        async () => {
          const response = await api.get("/api/v2/Market/Securities", {
            params: { market },
          });
          return response.data;
        },
        { operation: `SymbolList-${market}` }
      );

      const items = data?.data || [];
      const tickers = items
        .map((item) => item.Symbol || item.symbol)
        .filter(Boolean);

      logger.info(`📋 Lấy được ${tickers.length} symbol từ sàn ${market}`);
      allTickers = allTickers.concat(tickers);

      const enriched = tickers.map((ticker) => ({
        ticker,
        name: ticker, // Endpoint hiện tại không trả tên công ty đầy đủ - TODO bổ sung sau nếu SSI có field riêng
        assetType: "stock",
        exchange: market,
      }));
      enrichedSymbols = enrichedSymbols.concat(enriched);
    } catch (error) {
      logger.warn(`⚠️ Không lấy được symbol list sàn ${market}: ${error.message}`);
    }
  }

  // Loại trùng cho tickers (giữ behavior cũ)
  const uniqueTickers = [...new Set(allTickers)];

  // Loại trùng cho enrichedSymbols, giữ bản ghi đầu tiên gặp mỗi ticker
  const seen = new Set();
  const uniqueEnriched = enrichedSymbols.filter((s) => {
    if (seen.has(s.ticker)) return false;
    seen.add(s.ticker);
    return true;
  });

  return { tickers: uniqueTickers, enriched: uniqueEnriched };
};

const runSymbolListJob = async () => {
  logger.info("📅 Đang cập nhật danh sách symbol từ SSI...");

  const { tickers, enriched } = await fetchAllSymbols();

  if (tickers.length === 0) {
    logger.warn("⚠️ Không lấy được symbol nào từ SSI, giữ nguyên fallback .env");
    return;
  }

  symbolStore.setSymbols(tickers);

  // Đồng bộ sang Backend Core - lỗi ở đây KHÔNG làm fail job chính,
  // vì symbolStore đã cập nhật xong, Data_Collector vẫn hoạt động bình thường
  await symbolPublisher.publishSymbolList(enriched, "ssi");
};

const startSymbolListJob = () => {
  if (!config.cron.symbolList) {
    logger.warn("⚠️ CRON_SYMBOL_LIST chưa được cấu hình trong .env, bỏ qua job này");
    return;
  }

  cron.schedule(config.cron.symbolList, runSymbolListJob, {
    timezone: config.trading.timezone,
  });

  logger.info(`📅 Symbol List Job đã được lập lịch: ${config.cron.symbolList}`);
};

module.exports = {
  startSymbolListJob,
  runSymbolListJob,
};
