// src/config/ssi-api.js
const BASE_URL = process.env.SSI_API_URL || "https://fc-data.ssi.com.vn";

module.exports = {
  BASE_URL,
  AUTH: {
    GET_TOKEN: "/api/v2/Market/AccessToken",
  },
  MARKET: {
    SECURITIES: "/api/v2/Market/Securities",          
    SECURITIES_DETAILS: "/api/v2/Market/SecuritiesDetails",
    INDEX_LIST: "/api/v2/Market/IndexList",
    INDEX_COMPONENTS: "/api/v2/Market/IndexComponents",
    DAILY_OHLC: "/api/v2/Market/DailyOhlc",
    INTRADAY_OHLC: "/api/v2/Market/IntradayOhlc",
    DAILY_INDEX: "/api/v2/Market/DailyIndex",
  }
};