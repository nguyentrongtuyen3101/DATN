import type { MarketSymbol } from '@/features/symbols'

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

// Khớp handler.PredictionResponse - dự đoán của ML service (XGBoost, mỗi loại tài sản 1 mô hình)
export type Prediction = {
  modelName: string // vd xgb-crypto-20261011T020000
  targetTime: string // thời điểm giá được dự đoán
  predictedPrice: number
  confidence: number | null // tỉ lệ đoán đúng chiều khi kiểm tra walk-forward (0-1)
  createdAt: string
  basePrice: number | null // giá lúc dự đoán
  lowerPrice: number | null // khoảng dự đoán 80%, null = mô hình bản cũ
  upperPrice: number | null
  explanation: PredictionReason[] // yếu tố đóng góp nhiều nhất, lớn -> nhỏ
}

// Khớp domain.PredictionReason: contribution > 0 = đẩy dự đoán tăng (đơn vị log-return)
export type PredictionReason = {
  feature: string // tên đặc trưng của ML service: r_12, rsi_14, vol_z_48, time_of_day...
  value: number
  contribution: number
}

// Khớp handler.PredictionAccuracyResponse - kiểm chứng dự đoán đã tới hạn so với giá thật
export type PredictionAccuracy = {
  ticker: string
  days: number
  evaluated: number
  directionAccuracy: number | null // 0-1
  directionSamples: number
  meanAbsErrorPct: number | null
  naiveAbsErrorPct: number | null
  intervalCoverage: number | null // 0-1
  intervalSamples: number
}

export type RiskLevel = 'low' | 'medium' | 'high'

// Khớp handler.RiskProfileResponse - rủi ro tính từ nến 1 giờ 30 ngày gần nhất
export type RiskProfile = {
  ticker: string
  benchmark: string
  volatility: number | null // năm hoá, 0.35 = 35%
  maxDrawdown: number | null // -0.12 = -12%
  beta: number | null
  correlation: number | null
  level: RiskLevel | null // null = chưa đủ dữ liệu
  samples: number
  computedAt: string
}

// Khớp handler.AnomalyResponse
export type Anomaly = {
  symbol: MarketSymbol
  openTime: string
  close: number
  kinds: ('volume_spike' | 'price_move')[]
  volumeRatio: number | null
  returnPct: number | null
  zScore: number | null
  severity: number
}

// Khớp handler.PredictionSignalResponse - "Tín hiệu AI" trang chủ: dự đoán còn hiệu lực của 1 mã
export type PredictionSignal = {
  symbol: MarketSymbol
  prediction: Prediction
  currentPrice: number
  expectedChangePercent: number // % giá dự đoán so với giá hiện tại (dương = kỳ vọng tăng)
  riskLevel: RiskLevel | null
}

export type PredictionList = {
  ticker: string
  predictions: Prediction[]
}
