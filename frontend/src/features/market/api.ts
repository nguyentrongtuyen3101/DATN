import { apiGet } from '@/lib/http'

import type {
  CandleList,
  IndicatorResponse,
  IndicatorType,
  LatestPrice,
  PredictionList,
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

/** Dự đoán giá trong `hours` giờ gần đây trở đi, cũ -> mới (cần đăng nhập). */
export const getPredictions = async (ticker: string, hours = 24) => {
  const list = await apiGet<PredictionList>(`/predictions/${encodeURIComponent(ticker)}`, { hours })
  return list.predictions
}
