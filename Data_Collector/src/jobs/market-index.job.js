const cron = require("node-cron");
const moment = require("moment-timezone");
const config = require("../config");
const logger = require("../utils/logger");
const { shouldRunJob, getTodayString } = require("../utils/market-time");
const retry = require("../utils/retry");
const pricePublisher = require("../publishers/price.publisher");
const priceValidator = require("../validators/price.validator");
const symbolStore = require("../utils/symbol-store");
const ssiStream = require("../collectors/ssi-stream.collector");
const { createSsiApi } = require("../auth/ssi.auth");
const ssiApi = require("../config/ssi-api");

const api = createSsiApi();

/**
 * Lấy data 1 index từ SSI DailyIndex
 */
const fetchSingleIndex = async (indexId, date = getTodayString()) => {
  return retry(async () => {
    const response = await api.get(ssiApi.MARKET.DAILY_INDEX, {
      params: {
        indexId,
        fromDate: date,
        toDate: date,
        pageIndex: 1,
        pageSize: 10,
      },
    });

    const rawData = response.data;

    if (!rawData || !rawData.data || rawData.data.length === 0) {
      throw new Error(`Không có dữ liệu cho index ${indexId}`);
    }

    const latest = rawData.data[0];

    // DailyIndex trả Time = null nên lấy đầu phút hiện tại làm recorded_at:
    // cron 30s gọi 2 lần/phút -> cùng recorded_at -> backend upsert, mỗi index 1 snapshot/phút.
    const snapshotTime = moment().tz(config.trading.timezone).startOf("minute").toISOString();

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
      timestamp: snapshotTime,
    };

    if (!priceValidator.validate(indexData)) {
      throw new Error(`Dữ liệu index ${indexId} không hợp lệ`);
    }

    await pricePublisher.publishPrice(indexData);
    logger.debug(`📊 Đã publish index ${indexId}: ${indexData.price}`);

    return indexData;
  }, { operation: `SSI-INDEX-${indexId}` });
};

/**
 * Job thu thập chỉ số thị trường (toàn bộ chỉ số SSI liệt kê: VNINDEX, VN30, HNXIndex...)
 */
const startMarketIndexJob = () => {
  logger.info(`📅 Market Index Job đã được lập lịch: ${config.cron.marketIndex}`);

  cron.schedule(config.cron.marketIndex, async () => {
    try {
      if (!await shouldRunJob()) {
        logger.debug("⏸️ Ngoài giờ giao dịch, bỏ qua job thu thập chỉ số thị trường");
        return;
      }

      // Toàn bộ chỉ số trong SSI IndexList (symbol-list.job cập nhật). SSI DailyIndex chỉ nhận 1 mã / lần gọi.
      // Bỏ qua chỉ số đang có dữ liệu streaming (kênh MI hiện chỉ có chỉ số HOSE -> REST còn lo chỉ số HNX)
      const allIndices = symbolStore.getIndexSymbols();
      if (allIndices.length === 0) {
        logger.warn("⚠️ Danh sách chỉ số chưa sẵn sàng (đang chờ lấy từ SSI), bỏ qua lượt này");
        return;
      }
      const indexList = allIndices.filter((id) => !ssiStream.isFresh(id));
      if (indexList.length === 0) return;

      logger.info(`🚀 Bắt đầu job thu thập chỉ số thị trường (REST, ${indexList.length}/${allIndices.length} chỉ số)...`);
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
  fetchSingleIndex,
};