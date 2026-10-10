const axios = require("axios");
const config = require("../config");
const ssiApi = require("../config/ssi-api");   
const logger = require("../utils/logger");
const { createRateLimiter } = require("../utils/rate-limiter");

let accessToken = null;
let tokenExpiry = null;
let tokenRequest = null; // promise đang lấy token, để các request đồng thời dùng chung 1 lần gọi

// 1 limiter dùng chung cho MỌI axios instance SSI (stock, index, symbol job)
// vì giới hạn tần suất của SSI tính theo tài khoản, không theo instance.
const waitForSsiSlot = createRateLimiter(config.rateLimit.minInterval);

const getAccessToken = async () => {
  if (accessToken && tokenExpiry && (tokenExpiry - Date.now() > 30 * 60 * 1000)) {
    return accessToken;
  }

  if (!tokenRequest) {
    tokenRequest = requestAccessToken().finally(() => {
      tokenRequest = null;
    });
  }
  return tokenRequest;
};

const requestAccessToken = async () => {
  try {
    logger.info("🔑 Đang lấy Access Token mới từ SSI...");

    const response = await axios.post(
      `${ssiApi.BASE_URL}${ssiApi.AUTH.GET_TOKEN}`,   
      {
        consumerID: config.ssi.consumerId,
        consumerSecret: config.ssi.consumerSecret
      },
      {
        timeout: 10000,
        headers: { "Content-Type": "application/json" }
      }
    );

    const data = response.data?.data || response.data;
    
    if (data && (data.accessToken || data.token)) {
      accessToken = data.accessToken || data.token;
      tokenExpiry = Date.now() + (8 * 60 * 60 * 1000);

      logger.success("✅ Lấy Access Token SSI thành công");
      return accessToken;
    } else {
      throw new Error("Không nhận được accessToken từ SSI");
    }
  } catch (error) {
    logger.error("❌ Lấy SSI Access Token thất bại:", error.message);
    if (error.response) {
      logger.error(`   Status: ${error.response.status}`);
    }
    throw error;
  }
};

/**
 * Tạo axios instance cho SSI
 */
const createSsiApi = () => {
  const api = axios.create({
    baseURL: ssiApi.BASE_URL,                    // ← Dùng config
    timeout: config.ssi.timeout || 8000,
  });

  api.interceptors.request.use(async (req) => {
    await waitForSsiSlot();
    try {
      const token = await getAccessToken();
      req.headers.Authorization = `Bearer ${token}`;
    } catch (err) {
      logger.warn("⚠️ Không lấy được token cho request:", err.message);
    }
    return req;
  });

  return api;
};

module.exports = {
  getAccessToken,
  createSsiApi
};