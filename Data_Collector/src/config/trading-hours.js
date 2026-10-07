const moment = require("moment-timezone");
const config = require("./index");

/**
 * Trading Hours Utilities cho thị trường Việt Nam
 */

moment.tz.setDefault(config.trading.timezone);

/**
 * Kiểm tra xem hiện tại có đang trong giờ giao dịch không
 */
const isTradingTime = () => {
  const now = moment();
  const dayOfWeek = now.day();

  if (!config.trading.days.includes(dayOfWeek)) {
    return false;
  }

  const currentTime = now.format("HH:mm");

  const isMorning = currentTime >= config.trading.morningStart && 
                    currentTime <= config.trading.morningEnd;

  const isAfternoon = currentTime >= config.trading.afternoonStart && 
                      currentTime <= config.trading.afternoonEnd;

  return isMorning || isAfternoon;
};

/**
 * Kiểm tra có phải ngày giao dịch không
 */
const isTradingDay = () => {
  const now = moment();
  const dayOfWeek = now.day();
  return config.trading.days.includes(dayOfWeek);
};

/**
 * Lấy thời gian hiện tại theo format HH:mm
 */
const getCurrentTime = () => {
  return moment().format("HH:mm");
};

/**
 * Trả về phiên hiện tại (morning / afternoon)
 */
const getCurrentSession = () => {
  if (!isTradingTime()) return null;
  const time = getCurrentTime();
  return time <= config.trading.morningEnd ? "morning" : "afternoon";
};

module.exports = {
  isTradingTime,
  isTradingDay,
  getCurrentTime,
  getCurrentSession,
};