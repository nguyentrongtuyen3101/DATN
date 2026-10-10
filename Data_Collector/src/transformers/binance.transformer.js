/**
 * Binance Transformer - Chuẩn hóa dữ liệu từ Binance WebSocket
 * Giữ đồng nhất shape với ssi.collector để validator/publisher dùng chung
 */

/**
 * Stream kline_1m: Binance đẩy bản cập nhật của nến 1 phút đang chạy khoảng mỗi 2 giây.
 * OHLC và volume (k.v) là số LŨY KẾ của cả nến, không phải của riêng lần cập nhật,
 * nên recorded_at = thời điểm mở nến (k.t, tròn phút): backend upsert cùng 1 dòng tới khi nến đóng (k.x).
 */
const transformBinanceKline = (raw) => {
  const k = raw?.k;
  if (!k || !k.s || !k.c) {
    throw new Error("Dữ liệu Binance kline không hợp lệ");
  }

  const openTime = new Date(k.t).toISOString();
  const close = parseFloat(k.c);

  const transformed = {
    symbol: k.s.toUpperCase(),             // 'BTCUSDT'
    price: close,
    open: parseFloat(k.o),
    high: parseFloat(k.h),
    low: parseFloat(k.l),
    close: close,
    volume: parseFloat(k.v || 0),           // khối lượng theo đồng base (BTC, ETH...)
    source: "binance",
    timestamp: openTime,
    recorded_at: openTime,
    session: null,                          // crypto giao dịch 24/7, không có khái niệm phiên như stock
    metadata: {
      isClosed: k.x === true,
      trades: k.n ?? null,
      quoteVolume: parseFloat(k.q || 0),    // khối lượng theo USDT
    }
  };

  if (isNaN(transformed.price)) transformed.price = 0;
  if (isNaN(transformed.volume)) transformed.volume = 0;

  return transformed;
};

module.exports = { transformBinanceKline };
