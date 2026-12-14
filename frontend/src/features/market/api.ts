import { apiGet } from '@/lib/http'

import type {
  Anomaly,
  CandleList,
  IndicatorResponse,
  IndicatorType,
  LatestPrice,
  PredictionAccuracy,
  PredictionList,
  PredictionSignal,
  RiskProfile,
  Timeframe,
} from './types'

export const getLatestPrice = (ticker: string) =>
  apiGet<LatestPrice>(`/prices/${encodeURIComponent(ticker)}`)

export const getCandles = async (ticker: string, timeframe: Timeframe, limit: number) => {
  const list = await apiGet<CandleList>(`/candles/${encodeURIComponent(ticker)}`, {
    tf: timeframe,
    n: limit,
  })
  return list.candles
}

/** Chỉ báo kỹ thuật tính trên nến (cần đăng nhập - backend trả 401 nếu là Guest). */
export const getIndicator = async (
  ticker: string,
  type: IndicatorType,
  timeframe: Timeframe,
  limit: number,
) => {
  const result = await apiGet<IndicatorResponse>(`/indicators/${encodeURIComponent(ticker)}`, {
    type,
    tf: timeframe,
    n: limit,
  })
  return result.points
}

/**
 * Khoảng dự đoán cần lấy: `hours` giờ gần đây trở đi, hoặc từ mốc `from` (RFC3339) trở đi - backend chặn tối đa 31 ngày.
 */
export type PredictionWindow = { hours: number } | { from: string }

/** Dự đoán giá trong khoảng `window`, cũ -> mới (cần đăng nhập). */
export const getPredictions = async (ticker: string, window: PredictionWindow) => {
  const list = await apiGet<PredictionList>(`/predictions/${encodeURIComponent(ticker)}`, window)
  return list.predictions
}

export const getSignals = (limit: number) => apiGet<PredictionSignal[]>('/signals', { n: limit })

export const getPredictionAccuracy = (ticker: string, days = 7) =>
  apiGet<PredictionAccuracy>(`/predictions/${encodeURIComponent(ticker)}/accuracy`, { days })

export const getAnomalies = (limit: number) => apiGet<Anomaly[]>('/anomalies', { n: limit })

export const getRisk = (ticker: string) =>
  apiGet<RiskProfile>(`/risk/${encodeURIComponent(ticker)}`)
