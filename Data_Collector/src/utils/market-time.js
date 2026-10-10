const moment = require("moment-timezone");
const config = require("../config");
const logger = require("./logger");

moment.tz.setDefault(config.trading.timezone);

/**
 * Market Time Utilities cho thị trường chứng khoán Việt Nam
 */

// ─── Fallback: check giờ cứng với buffer ─────────────────────────────────

const isTradingTime = () => {
  const now = moment();
  const dayOfWeek = now.day();

  if (!config.trading.days.includes(dayOfWeek)) return false;

  const currentTime = now.format("HH:mm");

  const isMorning = currentTime >= config.trading.morningStart && 
                    currentTime <= config.trading.morningEnd;

  const isAfternoon = currentTime >= config.trading.afternoonStart && 
                      currentTime <= config.trading.afternoonEnd;

  return isMorning || isAfternoon;
};

const isTradingDay = () => {
  return config.trading.days.includes(moment().day());
};

/**
 * Hàm chính - Tạm thời chỉ dùng giờ cứng (ổn định)
 * Sau này có thể thêm market status khi endpoint ổn định
 */
const shouldRunJob = async () => {
  return isTradingDay() && isTradingTime();
//   logger.debug("🔧 TEST MODE: Force chạy job dù ngoài giờ giao dịch");
//   return true;
};

// ─── Helpers ──────────────────────────────────────────────────────────────

const getCurrentTime = () => moment().format("HH:mm");

const getCurrentDate = () => moment().format("YYYY-MM-DD");

/**
 * Ngày hôm nay theo giờ VN, format dd/MM/yyyy (format SSI yêu cầu cho fromDate/toDate)
 */
const getTodayString = () => moment().format("DD/MM/YYYY");

const getCurrentSession = () => {
  if (!isTradingTime()) return null;
  return getCurrentTime() <= config.trading.morningEnd ? "morning" : "afternoon";
};

module.exports = {
  isTradingTime,
  isTradingDay,
  shouldRunJob,
  getCurrentTime,
  getCurrentDate,
  getTodayString,
  getCurrentSession,
  isMarketOpen: isTradingTime,
};