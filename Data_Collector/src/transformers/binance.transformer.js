/**
 * Binance Transformer - Chuẩn hóa dữ liệu từ Binance WebSocket
 * Giữ đồng nhất shape với ssi.transformer.js để validator/publisher dùng chung
 */
const transformBinanceTrade = (raw) => {
  if (!raw || !raw.s || !raw.p) {
    throw new Error("Dữ liệu Binance không hợp lệ");
  }

  const price = parseFloat(raw.p || 0);
  const volume = parseFloat(raw.q || 0);

  const transformed = {
    symbol: raw.s.toUpperCase(),           // 'BTCUSDT'
    price: price,
    open: price,                            // 1 tick = 1 điểm dữ liệu, open=high=low=close
    high: price,
    low: price,
    close: price,
    volume: volume,
    change: 0,                              // không tính được trên 1 tick, để Analytics xử lý sau
    changePercent: 0,
    source: "binance",
    timestamp: new Date(raw.T).toISOString(),
    recorded_at: new Date(raw.T).toISOString(),
    session: null,                          // crypto giao dịch 24/7, không có khái niệm phiên như stock
    metadata: {
      tradeId: raw.t || null,
      isBuyerMaker: raw.m ?? null,
    }
  };

  if (isNaN(transformed.price)) transformed.price = 0;
  if (isNaN(transformed.volume)) transformed.volume = 0;

  return transformed;
};

module.exports = { transformBinanceTrade };
