const cron = require("node-cron");
const config = require("../config");
const logger = require("../utils/logger");
const { shouldRunJob } = require("../utils/market-time");
const retry = require("../utils/retry");
const pricePublisher = require("../publishers/price.publisher");
const { createSsiApi } = require("../auth/ssi.auth");
const ssiApi = require("../config/ssi-api");

const api = createSsiApi();

/**
 * Helper: lấy ngày hôm nay theo format dd/MM/yyyy
 */
const getTodayString = () => {
  const now = new Date();
  const dd = String(now.getDate()).padStart(2, "0");
  const mm = String(now.getMonth() + 1).padStart(2, "0");
  const yyyy = now.getFullYear();
  return `${dd}/${mm}/${yyyy}`;
};

/**
 * Lấy data 1 index từ SSI DailyIndex
 */
const fetchSingleIndex = async (indexId) => {
  return retry(async () => {
    const today = getTodayString();

    const response = await api.get(ssiApi.MARKET.DAILY_INDEX, {
      params: {
        indexId,
        fromDate: today,
        toDate: today,
        pageIndex: 1,
        pageSize: 10,
      },
    });

    const rawData = response.data;

    if (!rawData || !rawData.data || rawData.data.length === 0) {
      throw new Error(`Không có dữ liệu cho index ${indexId}`);
    }

    const latest = rawData.data[0];

    const indexData = {
      symbol: indexId,
      price: parseFloat(latest.IndexValue),
      volume: parseFloat(latest.TotalMatchVol || 0),
      open: null,
      high: null,
      low: null,
      change: parseFloat(latest.Change || 0),
      ratioChange: parseFloat(latest.RatioChange || 0),
      advances: parseInt(latest.Advances || 0),
      declines: parseInt(latest.Declines || 0),
      noChanges: parseInt(latest.NoChanges || 0),
      source: "ssi",
      timestamp: new Date().toISOString(),
    };

    await pricePublisher.publishPrice(indexData);
    logger.debug(`📊 Đã publish index ${indexId}: ${indexData.price}`);

    return indexData;
  }, { operation: `SSI-INDEX-${indexId}` });
};

/**
 * Job thu thập chỉ số thị trường (VN-Index, HNX-Index, UPCOM-Index)
 */
const startMarketIndexJob = () => {
  logger.info(`📅 Market Index Job đã được lập lịch: ${config.cron.marketIndex}`);

  cron.schedule(config.cron.marketIndex, async () => {
    try {
      if (!await shouldRunJob()) {
        logger.debug("⏸️ Ngoài giờ giao dịch, bỏ qua job thu thập chỉ số thị trường");
        return;
      }

      logger.info("🚀 Bắt đầu job thu thập chỉ số thị trường...");

      const indexList = config.defaultIndexSymbols; 
      const results = await Promise.allSettled(
        indexList.map(indexId => fetchSingleIndex(indexId))
      );

      const successful = results.filter(r => r.status === "fulfilled").length;
      logger.info(`✅ Job thu thập chỉ số thị trường hoàn thành: ${successful}/${indexList.length}`);
    } catch (error) {
      logger.error("❌ Lỗi khi chạy Market Index Job:", error.message);
    }
  }, {
    timezone: config.trading.timezone,
  });
};

module.exports = {
  startMarketIndexJob,
};