const config = require("../config");
const logger = require("./logger");

/**
 * Symbol Store - lưu danh sách symbol đang niêm yết trong memory.
 * Được symbol-list.job.js cập nhật mỗi ngày lúc 8h sáng.
 * Nếu chưa có data (vd: server mới start, chưa tới 8h, hoặc job fetch lỗi)
 * thì fallback dùng DEFAULT_SYMBOLS trong .env.
 */

let cachedSymbols = null; // null = chưa fetch lần nào
let lastUpdated = null;

/**
 * Lấy danh sách symbol hiện tại
 * @returns {string[]}
 */
const getSymbols = () => {
  if (cachedSymbols && cachedSymbols.length > 0) {
    return cachedSymbols;
  }
  // Fallback - chưa có data động
  return config.defaultSymbols;
};

/**
 * Lấy danh sách index symbol (VNINDEX, HNXINDEX...) - giữ hardcode vì
 * đây là index cố định, không thay đổi như symbol cổ phiếu thường.
 * @returns {string[]}
 */
const getIndexSymbols = () => {
  return config.defaultIndexSymbols;
};

/**
 * Cập nhật danh sách symbol (gọi từ symbol-list.job.js sau khi fetch SSI)
 * @param {string[]} symbols
 */
const setSymbols = (symbols) => {
  if (!Array.isArray(symbols) || symbols.length === 0) {
    logger.warn("⚠️ setSymbols() nhận danh sách rỗng, bỏ qua, giữ data cũ");
    return;
  }
  cachedSymbols = symbols;
  lastUpdated = new Date().toISOString();
  logger.info(`✅ Symbol store đã cập nhật: ${symbols.length} symbol (lúc ${lastUpdated})`);
};

/**
 * Có đang dùng data động (đã fetch từ SSI) hay đang fallback .env
 */
const isDynamic = () => cachedSymbols !== null && cachedSymbols.length > 0;

const getLastUpdated = () => lastUpdated;

module.exports = {
  getSymbols,
  getIndexSymbols,
  setSymbols,
  isDynamic,
  getLastUpdated,
};
