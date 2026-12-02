module.exports = {
  wsBaseUrl: process.env.BINANCE_WS_BASE_URL || "wss://stream.binance.com:9443/stream",
  restBaseUrl: process.env.BINANCE_REST_BASE_URL || "https://api.binance.com",
  // kline_1m thay cho trade: Binance tự gộp nến 1 phút với volume đầy đủ,
  // không bị mất volume do throttle như khi lấy từng giao dịch
  streamType: "kline_1m",
  throttleMs: parseInt(process.env.BINANCE_THROTTLE_MS || "1000", 10),
  // Độ trễ lần kết nối lại đầu tiên, các lần sau gấp đôi (tối đa 60s), không giới hạn số lần
  reconnectDelayMs: parseInt(process.env.BINANCE_RECONNECT_DELAY_MS || "5000", 10),

  // Lấy bù nến bị lỡ khi kết nối lại / khởi động lại: tối đa bao nhiêu giờ gần nhất, giãn cách giữa 2 request REST
  backfillMaxHours: parseFloat(process.env.BINANCE_BACKFILL_MAX_HOURS || "24"),
  backfillRequestIntervalMs: parseInt(process.env.BINANCE_BACKFILL_REQUEST_INTERVAL_MS || "100", 10),

  // Danh mục crypto = mọi cặp spot đang giao dịch định giá bằng đồng này
  quoteAsset: "USDT",
  // Binance: tối đa 1024 stream / kết nối, 5 message điều khiển (SUBSCRIBE...) / giây / kết nối
  maxStreamsPerConnection: 1024,
  subscribeBatchSize: 200,
  subscribeIntervalMs: 300,
  // Watchlist (lấy giá real-time) = top N cặp theo khối lượng giao dịch 24h, cập nhật mỗi ngày.
  // N lớn hơn số cặp hiện có (~500) = lấy toàn bộ; chặn ở giới hạn stream của 1 kết nối
  watchlistTop: Math.min(parseInt(process.env.CRYPTO_WATCHLIST_TOP || "10", 10), 1024),
  // "Giữ chỗ": coin đang theo dõi chỉ bị loại khi rơi khỏi top (N x hệ số này) -> danh sách không đổi
  // liên tục theo biến động ngắn hạn, lịch sử giá của từng coin không bị đứt quãng
  watchlistStickyFactor: 2,
  // Stablecoin / tiền pháp định gắn USD: giá luôn ~1 USDT, không có ý nghĩa theo dõi / dự đoán.
  // Đây là quy tắc loại trừ theo nhóm tài sản, không phải danh sách theo dõi.
  excludedBaseAssets: [
    "USDC", "FDUSD", "TUSD", "USDP", "DAI", "BUSD", "USD1", "RLUSD", "USDE", "PYUSD", "XUSD", "BFUSD",
    "EUR", "EURI", "AEUR",
  ],
};
