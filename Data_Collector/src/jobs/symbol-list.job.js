const cron = require("node-cron");
const config = require("../config");
const logger = require("../utils/logger");
const retry = require("../utils/retry");
const symbolStore = require("../utils/symbol-store");
const symbolPublisher = require("../publishers/symbol.publisher");
const { createSsiApi } = require("../auth/ssi.auth");
const ssiApi = require("../config/ssi-api");

const api = createSsiApi();

const MARKETS = ["HOSE", "HNX", "UPCOM"];
const PAGE_SIZE = 1000;     // SSI chỉ chấp nhận 10, 20, 50, 100 hoặc 1000
const MAX_PAGES = 10;       // chặn vòng lặp vô hạn nếu SSI trả totalRecord sai
const STOCK_SEC_TYPE = "S"; // SecuritiesDetails.SecType: S=cổ phiếu, W=chứng quyền, D=trái phiếu, E=ETF, U=quỹ
// Lấy danh mục lỗi lúc khởi động -> thử lại sau khoảng này (thay cho danh sách mã dự phòng trong .env)
const RETRY_INTERVAL_MS = 5 * 60 * 1000;

/**
 * Gọi SSI có retry, trả về body JSON. validate(body) ném lỗi nếu dữ liệu chưa dùng được -> cũng được thử lại
 * (SSI đôi khi trả "Success" kèm dữ liệu rỗng / thiếu).
 */
const ssiGet = (path, params, operation, validate) =>
  retry(
    async () => {
      const body = (await api.get(path, { params })).data;
      validate?.(body);
      return body;
    },
    { operation }
  );

/** Các dòng chứng khoán trong 1 trang SecuritiesDetails. */
const pageRows = (body) => (body?.data || []).flatMap((block) => block.RepeatedInfo || []);

// totalRecord của SSI thường lệch vài dòng so với số dòng thật (HNX báo 450, luôn trả 448) -> cho phép hụt
// chừng này dòng mỗi trang; trang hụt nhiều / rỗng mới là SSI trả thiếu
const MISSING_ROWS_TOLERANCE = 5;

/**
 * Số dòng 1 trang phải có theo totalRecord (trang giữa đủ PAGE_SIZE, trang cuối phần còn lại). Hàm thuần.
 */
const expectedPageRows = (totalRecord, pageIndex, pageSize = PAGE_SIZE) =>
  Math.max(0, Math.min(pageSize, totalRecord - (pageIndex - 1) * pageSize));

/**
 * Trang hụt dòng = SSI trả thiếu -> phải thử lại, không được coi là đã hết dữ liệu. Hàm thuần.
 * Từng có lần trang 2 của HOSE trả rỗng: danh sách 297/403 mã bị coi là đầy đủ, backend ngừng ~100 mã HOSE.
 */
const isPageShort = (got, expected) =>
  (expected > 0 && got === 0) || got < expected - MISSING_ROWS_TOLERANCE;

/** Gộp khoảng trắng; SSI hay chèn khoảng trắng không ngắt dòng (U+00A0) vào tên. */
const cleanText = (value) => (value || "").replace(/\s+/g, " ").trim();

/**
 * Toàn bộ cổ phiếu của 1 sàn qua SecuritiesDetails, phân trang theo totalRecord.
 * Không dùng endpoint Securities: thực tế nó chỉ trả vài mã thay đổi gần đây (HOSE: 6 chứng quyền).
 * Trang nào hụt dòng (isPageShort) thì thử lại, vẫn hụt thì ném lỗi -> danh sách không bị coi là đầy đủ.
 */
const fetchMarketStocks = async (market) => {
  const stocks = [];
  let fetched = 0;
  let totalRecord = 0;

  for (let pageIndex = 1; pageIndex <= MAX_PAGES; pageIndex++) {
    const body = await ssiGet(
      ssiApi.MARKET.SECURITIES_DETAILS,
      { market, pageIndex, pageSize: PAGE_SIZE },
      `SymbolList-${market}-p${pageIndex}`,
      (b) => {
        const got = pageRows(b).length;
        const expected = expectedPageRows(parseInt(b?.totalRecord || 0, 10), pageIndex);
        if (isPageShort(got, expected)) throw new Error(`trang ${pageIndex} chỉ có ${got}/${expected} dòng`);
      }
    );

    const rows = pageRows(body);
    fetched += rows.length;
    stocks.push(
      ...rows
        .filter((row) => row.SecType === STOCK_SEC_TYPE && row.Symbol)
        .map((row) => ({
          ticker: row.Symbol,
          name: cleanText(row.SymbolName || row.SymbolEngName) || row.Symbol,
          assetType: "stock",
          exchange: market,
        }))
    );

    totalRecord = parseInt(body?.totalRecord || 0, 10);
    if (rows.length === 0 || pageIndex * PAGE_SIZE >= totalRecord) break;
  }

  if (isPageShort(fetched, totalRecord)) {
    throw new Error(`chỉ lấy được ${fetched}/${totalRecord} dòng`);
  }
  return stocks;
};

/**
 * Cổ phiếu niêm yết trên cả 3 sàn, đã loại trùng ticker.
 * complete = lấy được đủ cả 3 sàn: chỉ khi đó backend mới được ngừng các mã không còn trong danh sách
 * (1 sàn lỗi mà vẫn gửi "đầy đủ" thì backend sẽ ngừng nhầm toàn bộ mã của sàn đó).
 */
const fetchAllStocks = async () => {
  const byTicker = new Map();
  let complete = true;

  for (const market of MARKETS) {
    try {
      const stocks = await fetchMarketStocks(market);
      logger.info(`📋 Lấy được ${stocks.length} cổ phiếu từ sàn ${market}`);
      if (stocks.length === 0) complete = false;
      for (const stock of stocks) {
        if (!byTicker.has(stock.ticker)) byTicker.set(stock.ticker, stock);
      }
    } catch (error) {
      complete = false;
      logger.warn(`⚠️ Không lấy được danh sách cổ phiếu sàn ${market}: ${error.message}`);
    }
  }

  return { stocks: [...byTicker.values()], complete };
};

/**
 * Toàn bộ chỉ số từ SSI IndexList (kèm sàn, tên) - thay cho danh sách cấu hình tay + đoán sàn qua tên mã.
 * Dữ liệu tên của SSI không sạch: nhiều chỉ số không có tên, vài chỉ số bị gán nhầm tên của chỉ số khác
 * (VNFINLEAD / VNFINSELECT đều mang tên "Vietnam Diamond Index") -> tên trống hoặc bị nhiều mã dùng chung
 * thì dùng mã làm tên, thà ngắn còn hơn sai.
 */
const fetchIndices = async () => {
  const body = await ssiGet(
    ssiApi.MARKET.INDEX_LIST,
    { pageIndex: 1, pageSize: PAGE_SIZE },
    "IndexList"
  );

  const rows = (body?.data || [])
    .map((row) => ({
      code: cleanText(row.IndexCode),
      name: cleanText(row.IndexName),
      exchange: cleanText(row.Exchange),
    }))
    .filter((row) => row.code);

  const nameCount = new Map();
  for (const row of rows) {
    if (row.name) nameCount.set(row.name, (nameCount.get(row.name) || 0) + 1);
  }

  return rows.map((row) => ({
    ticker: row.code,
    name: row.name && nameCount.get(row.name) === 1 ? row.name : row.code,
    assetType: "index",
    exchange: row.exchange,
  }));
};

/** Danh sách mã thành phần của 1 chỉ số (vd VN30), dùng làm watchlist poll giá cổ phiếu. */
const fetchIndexComponents = async (indexCode) => {
  const body = await ssiGet(
    ssiApi.MARKET.INDEX_COMPONENTS,
    { indexCode, pageIndex: 1, pageSize: 100 },
    `IndexComponents-${indexCode}`
  );

  return (body?.data || [])
    .flatMap((block) => block.IndexComponent || [])
    .map((component) => component.StockSymbol)
    .filter(Boolean);
};

/** Mã cần poll giá: thành phần WATCHLIST_INDEX nếu có cấu hình, ngược lại toàn bộ cổ phiếu. */
const resolveWatchlist = async (stocks) => {
  const indexCode = config.ssi.watchlistIndex;
  if (!indexCode) return stocks.map((s) => s.ticker);

  try {
    const components = await fetchIndexComponents(indexCode);
    logger.info(`🎯 Watchlist ${indexCode}: ${components.length} mã`);
    return components;
  } catch (error) {
    logger.warn(`⚠️ Không lấy được thành phần ${indexCode}: ${error.message}`);
    return [];
  }
};

/** Chỉ số: đồng bộ danh mục + cập nhật danh sách chỉ số cần lấy giá. Trả về true nếu thành công. */
const syncIndices = async () => {
  try {
    const indices = await fetchIndices();
    if (indices.length === 0) throw new Error("IndexList không trả về chỉ số nào");

    // Danh sách đầy đủ (complete) -> backend ngừng các chỉ số SSI không còn liệt kê.
    // Chưa đăng ký được với backend thì chưa lấy giá (tick của mã chưa đăng ký sẽ vào DLQ)
    // Chỉ số nào cũng được lấy giá (market-index.job) -> đều tracked
    const published = await symbolPublisher.publishSymbolList(indices.map((i) => ({ ...i, tracked: true })), "ssi", {
      assetType: "index",
      complete: true,
    });
    if (!published) return false;
    symbolStore.setIndexSymbols(indices.map((i) => i.ticker));
    return true;
  } catch (error) {
    logger.warn(`⚠️ Không lấy được danh sách chỉ số: ${error.message}`);
    return false;
  }
};

/** Cổ phiếu: đồng bộ danh mục + cập nhật watchlist. Trả về true nếu có watchlist để poll giá. */
const syncStocks = async () => {
  const { stocks, complete } = await fetchAllStocks();
  const watchlist = await resolveWatchlist(stocks);

  // Mã mới niêm yết có thể đã vào chỉ số nhưng SecuritiesDetails chưa có (vd TCX trong VN30)
  // -> vẫn phải đăng ký, nếu không mọi tick của nó đều vào DLQ.
  const known = new Set(stocks.map((s) => s.ticker));
  const missing = watchlist
    .filter((ticker) => !known.has(ticker))
    .map((ticker) => ({ ticker, name: ticker, assetType: "stock", exchange: "" }));
  if (missing.length > 0) {
    logger.info(`➕ Đăng ký thêm ${missing.length} mã watchlist không có trong danh sách SSI: ${missing.map((s) => s.ticker).join(",")}`);
  }

  // tracked: mã có giá cập nhật -> có streaming thì mọi cổ phiếu, không thì chỉ watchlist REST
  const watched = new Set(watchlist);
  const tracked = (ticker) => config.ssi.streamEnabled || watched.has(ticker);
  const toRegister = stocks.concat(missing).map((s) => ({ ...s, tracked: tracked(s.ticker) }));
  if (toRegister.length > 0) {
    // Cả lô upsert trong 1 câu SQL ở backend (vài chục ms) -> gửi 1 message là đủ, không cần chia ưu tiên
    const published = await symbolPublisher.publishSymbolList(toRegister, "ssi", { assetType: "stock", complete });
    // Đăng ký xong mới cho luồng streaming gửi giá các mã này (mã chưa đăng ký -> tick vào DLQ)
    if (published) symbolStore.setStockCatalog(toRegister.map((s) => s.ticker), { complete });
  } else {
    logger.warn("⚠️ Không lấy được cổ phiếu nào từ SSI");
  }

  if (watchlist.length === 0) {
    logger.warn("⚠️ Watchlist rỗng, giữ nguyên danh sách đang poll (nếu có)");
    return false;
  }
  symbolStore.setSymbols(watchlist);
  return true;
};

/**
 * Đồng bộ danh mục (chỉ số + cổ phiếu) với SSI rồi gửi sang Backend Core.
 * @returns {Promise<boolean>} true nếu đã có đủ danh sách chỉ số + watchlist để poll giá
 */
const runSymbolListJob = async () => {
  logger.info("📅 Đang cập nhật danh sách symbol từ SSI...");
  const indicesOk = await syncIndices();
  const stocksOk = await syncStocks();
  return indicesOk && stocksOk;
};

/**
 * Chạy lần đầu lúc khởi động; lỗi (SSI chập chờn) thì tự thử lại mỗi RETRY_INTERVAL_MS tới khi đủ dữ liệu,
 * trong lúc đó job giá dùng danh sách đang có (rỗng thì bỏ qua lượt).
 */
const runSymbolListJobWithRetry = async () => {
  const ok = await runSymbolListJob();
  if (!ok) {
    logger.warn(`⚠️ Danh mục chưa đầy đủ, thử lại sau ${RETRY_INTERVAL_MS / 60000} phút`);
    setTimeout(() => void runSymbolListJobWithRetry(), RETRY_INTERVAL_MS).unref();
  }
  return ok;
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
  runSymbolListJobWithRetry,
  fetchAllStocks,
  fetchIndices,
  fetchIndexComponents,
  expectedPageRows,
  isPageShort,
};
