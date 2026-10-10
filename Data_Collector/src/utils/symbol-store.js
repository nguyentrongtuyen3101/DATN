const logger = require("./logger");

/**
 * Symbol Store - danh sách mã cần lấy giá, giữ trong memory, do symbol-list.job.js (SSI) và
 * crypto-list.job.js (Binance) cập nhật lúc khởi động + mỗi ngày:
 *  - danh mục cổ phiếu: mọi cổ phiếu đã đăng ký với backend - luồng streaming SSI chỉ gửi giá các mã này
 *    (luồng có cả chứng quyền, phái sinh, trái phiếu... backend không biết -> tick vào DLQ)
 *  - watchlist cổ phiếu (REST dự phòng khi mất streaming): thành phần WATCHLIST_INDEX (vd VN30)
 *  - chỉ số: toàn bộ chỉ số trong SSI IndexList
 *  - crypto: top coin theo khối lượng 24h trên Binance (crypto-list.job)
 * Không có danh sách dự phòng trong .env: chưa lấy được thì danh sách rỗng, job giá bỏ qua lượt và
 * job tự thử lại; lần cập nhật sau lỗi thì giữ nguyên danh sách cũ.
 */

let watchlist = [];
let stockCatalog = new Set();
let indexSymbols = [];
let indexSet = new Set();
let cryptoSymbols = [];
let lastUpdated = null;

const replaceList = (label, list, apply) => {
  if (!Array.isArray(list) || list.length === 0) {
    logger.warn(`⚠️ Danh sách ${label} mới rỗng, giữ danh sách cũ`);
    return;
  }
  apply([...list]);
  lastUpdated = new Date().toISOString();
  logger.info(`✅ Symbol store: ${list.length} ${label} (lúc ${lastUpdated})`);
};

/** Cổ phiếu cần lấy giá @returns {string[]} */
const getSymbols = () => watchlist;

const setSymbols = (symbols) => replaceList("cổ phiếu watchlist", symbols, (l) => (watchlist = l));

/** Chỉ số cần lấy giá @returns {string[]} */
const getIndexSymbols = () => indexSymbols;

const setIndexSymbols = (symbols) =>
  replaceList("chỉ số", symbols, (l) => {
    indexSymbols = l;
    indexSet = new Set(l);
  });

const hasIndex = (ticker) => indexSet.has(ticker);

/**
 * Cập nhật danh mục cổ phiếu. complete = danh sách đầy đủ -> thay hẳn; không đầy đủ (1 sàn lỗi) -> chỉ thêm,
 * không bỏ mã cũ (backend cũng không ngừng mã nào trong trường hợp này).
 */
const setStockCatalog = (tickers, { complete }) => {
  if (!Array.isArray(tickers) || tickers.length === 0) return;
  stockCatalog = complete ? new Set(tickers) : new Set([...stockCatalog, ...tickers]);
  logger.info(`✅ Symbol store: danh mục ${stockCatalog.size} cổ phiếu${complete ? "" : " (gộp thêm, danh sách nguồn chưa đầy đủ)"}`);
};

const hasStock = (ticker) => stockCatalog.has(ticker);

/** Cặp crypto đang lấy giá real-time, vd ["BTCUSDT"] @returns {string[]} */
const getCryptoSymbols = () => cryptoSymbols;

const setCryptoSymbols = (symbols) => replaceList("cặp crypto", symbols, (l) => (cryptoSymbols = l));

const getLastUpdated = () => lastUpdated;

module.exports = {
  getSymbols,
  setSymbols,
  getIndexSymbols,
  setIndexSymbols,
  hasIndex,
  setStockCatalog,
  hasStock,
  getCryptoSymbols,
  setCryptoSymbols,
  getLastUpdated,
};
