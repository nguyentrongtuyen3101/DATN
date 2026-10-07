/**
 * SSI Transformer - Chuẩn hóa dữ liệu từ SSI API
 */
const transformSsiPrice = (rawData, symbol) => {
  if (!rawData || !rawData.data) {
    throw new Error(`Dữ liệu SSI không hợp lệ cho symbol ${symbol}`);
  }

  const d = rawData.data;

  const transformed = {
    symbol: symbol.toUpperCase(),
    price: parseFloat(d.lastPrice || d.price || 0),
    open: parseFloat(d.openPrice || 0),
    high: parseFloat(d.highPrice || 0),
    low: parseFloat(d.lowPrice || 0),
    close: parseFloat(d.lastPrice || d.price || 0),
    volume: parseFloat(d.volume || d.totalVolume || 0),
    change: parseFloat(d.change || 0),
    changePercent: parseFloat(d.changePercent || 0),
    source: "ssi",
    timestamp: new Date().toISOString(),
    recorded_at: new Date().toISOString(),
    session: require("../utils/market-time").getCurrentSession?.() || null,
    metadata: {
      board: d.board || null,
      tradingStatus: d.tradingStatus || null,
    }
  };

  // Làm sạch dữ liệu
  if (isNaN(transformed.price)) transformed.price = 0;
  if (isNaN(transformed.volume)) transformed.volume = 0;

  return transformed;
};

/**
 * Transform nhiều symbol cùng lúc
 */
const transformSsiPrices = (rawResults) => {
  return rawResults
    .filter(result => result.status === "fulfilled" && result.value)
    .map(result => transformSsiPrice(result.value, result.symbol));
};

module.exports = {
  transformSsiPrice,
  transformSsiPrices,
};