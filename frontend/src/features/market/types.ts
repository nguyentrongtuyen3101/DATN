// Khớp handler.LatestPriceResponse / CandleResponse / IndicatorResponse của backend_core
export type Timeframe = '1m' | '5m' | '1h' | '1d'

export type LatestPrice = {
  ticker: string
  price: number
  open: number | null // null với index
  high: number | null
  low: number | null
  volume: number
  source: string
  recordedAt: string
}

export type Candle = {
  time: string // thời điểm mở nến
  open: number
  high: number
  low: number
  close: number
  volume: number
}

export type CandleList = {
  ticker: string
  timeframe: Timeframe
  candles: Candle[]
}

export type PriceChange = {
  change: number
  percent: number
  // So với giá đóng cửa phiên trước, hoặc giá mở cửa nếu mới có dữ liệu 1 phiên
  reference: 'previous-close' | 'open'
}

// rsi (14), macd (12, 26, 9), bb = Bollinger Bands (20, 2) - tham số cố định ở backend
export type IndicatorType = 'rsi' | 'macd' | 'bb'

export type IndicatorPoint = {
  time: string // thời điểm mở nến, trùng với Candle.time
  // rsi: {rsi} · macd: {macd, signal, histogram} · bb: {upper, middle, lower}
  // null ở giai đoạn đầu chưa đủ nến để tính (warm-up)
  values: Record<string, number | null>
}

export type IndicatorResponse = {
  ticker: string
  timeframe: Timeframe
  type: IndicatorType
  points: IndicatorPoint[]
}
