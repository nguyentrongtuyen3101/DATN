const logger = require("./logger");

/**
 * Symbol Store - danh sách mã cần lấy giá, giữ trong memory, do symbol-list.job.js (SSI) và
 * crypto-list.job.js (Binance) cập nhật lúc khởi động + mỗi ngày:
 *  - watchlist cổ phiếu: thành phần WATCHLIST_INDEX (vd VN30), hoặc toàn bộ cổ phiếu nếu không cấu hình
 *  - chỉ số: toàn bộ chỉ số trong SSI IndexList
 *  - crypto: top coin theo khối lượng 24h trên Binance (crypto-list.job)
 * Không có danh sách dự phòng trong .env: chưa lấy được thì danh sách rỗng, job giá bỏ qua lượt và
 * job tự thử lại; lần cập nhật sau lỗi thì giữ nguyên danh sách cũ.
 */

let watchlist = [];
let indexSymbols = [];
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

const setIndexSymbols = (symbols) => replaceList("chỉ số", symbols, (l) => (indexSymbols = l));

/** Cặp crypto đang lấy giá real-time, vd ["BTCUSDT"] @returns {string[]} */
const getCryptoSymbols = () => cryptoSymbols;

const setCryptoSymbols = (symbols) => replaceList("cặp crypto", symbols, (l) => (cryptoSymbols = l));

const getLastUpdated = () => lastUpdated;

module.exports = {
  getSymbols,
  setSymbols,
  getIndexSymbols,
  setIndexSymbols,
  getCryptoSymbols,
  setCryptoSymbols,
  getLastUpdated,
};
