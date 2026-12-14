import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'

import { ApiError } from '@/lib/http'

import {
  getAnomalies,
  getCandles,
  getIndicator,
  getLatestPrice,
  getPredictionAccuracy,
  getPredictions,
  getRisk,
  getSignals,
  type PredictionWindow,
} from './api'
import { subscribeLivePrice } from './live-feed'
import type { IndicatorType, LatestPrice, Timeframe } from './types'

export const marketKeys = {
  all: ['market'] as const,
  price: (ticker: string) => [...marketKeys.all, 'price', ticker] as const,
  candles: (ticker: string, timeframe: Timeframe, limit: number) =>
    [...marketKeys.all, 'candles', ticker, timeframe, limit] as const,
  indicator: (ticker: string, type: IndicatorType, timeframe: Timeframe, limit: number) =>
    [...marketKeys.all, 'indicator', ticker, type, timeframe, limit] as const,
  predictions: (ticker: string, window: PredictionWindow) =>
    [...marketKeys.all, 'predictions', ticker, window] as const,
  signals: (limit: number) => [...marketKeys.all, 'signals', limit] as const,
  accuracy: (ticker: string) => [...marketKeys.all, 'accuracy', ticker] as const,
  anomalies: (limit: number) => [...marketKeys.all, 'anomalies', limit] as const,
  risk: (ticker: string) => [...marketKeys.all, 'risk', ticker] as const,
}

/**
 * Nhận giá realtime của mã qua luồng SSE dùng chung. onTick luôn là bản mới nhất (không cần useCallback).
 * enabled = false thì không đăng ký.
 */
export function useLivePrice(ticker: string, onTick: (tick: LatestPrice) => void, enabled = true) {
  const onTickRef = useRef(onTick)
  useEffect(() => {
    onTickRef.current = onTick
  })

  useEffect(() => {
    if (!enabled || !ticker) return
    return subscribeLivePrice(ticker, (tick) => onTickRef.current(tick))
  }, [ticker, enabled])
}

/**
 * Giá mới nhất; null nếu mã chưa có dữ liệu (backend trả 404) - không coi là lỗi.
 * Tải 1 lần qua API rồi cập nhật realtime qua SSE; vẫn tải lại định kỳ phòng khi luồng realtime gián đoạn.
 */
export function useLatestPrice(ticker: string) {
  const queryClient = useQueryClient()
  useLivePrice(ticker, (tick) => queryClient.setQueryData(marketKeys.price(ticker), tick))

  return useQuery({
    queryKey: marketKeys.price(ticker),
    queryFn: async () => {
      try {
        return await getLatestPrice(ticker)
      } catch (error) {
        if (error instanceof ApiError && error.status === 404) return null
        throw error
      }
    },
    refetchInterval: 60_000,
  })
}

export function useCandles(ticker: string, timeframe: Timeframe, limit: number) {
  return useQuery({
    queryKey: marketKeys.candles(ticker, timeframe, limit),
    queryFn: () => getCandles(ticker, timeframe, limit),
    // Backend gộp nến mỗi 30 giây
    refetchInterval: 60_000,
  })
}

/** Chỉ báo kỹ thuật; enabled = false khi chưa bật chỉ báo đó hoặc người dùng chưa đăng nhập. */
export function useIndicator(
  ticker: string,
  type: IndicatorType,
  timeframe: Timeframe,
  limit: number,
  enabled: boolean,
) {
  return useQuery({
    queryKey: marketKeys.indicator(ticker, type, timeframe, limit),
    queryFn: () => getIndicator(ticker, type, timeframe, limit),
    enabled,
    // Cùng nhịp với nến để 2 bên không lệch nhau
    refetchInterval: 60_000,
  })
}

/** Khoảng mặc định: đủ cho thẻ Dự đoán AI (dự đoán còn hiệu lực + độ chính xác gần đây). */
export const DEFAULT_PREDICTION_WINDOW: PredictionWindow = { hours: 24 }

/**
 * Dự đoán giá của ML service trong khoảng `window`; enabled = false khi người dùng chưa đăng nhập.
 * Cùng ticker + window thì dùng chung cache (biểu đồ và thẻ Dự đoán AI).
 */
export function usePredictions(
  ticker: string,
  enabled: boolean,
  window: PredictionWindow = DEFAULT_PREDICTION_WINDOW,
) {
  return useQuery({
    queryKey: marketKeys.predictions(ticker, window),
    queryFn: () => getPredictions(ticker, window),
    enabled,
    // Đổi khoảng (đổi khung / nến trượt sang ngày mới) -> giữ dữ liệu cũ tới khi có bản mới, không chớp trống
    placeholderData: keepPreviousData,
    // ML service dự đoán mỗi khi có nến 5 phút mới
    refetchInterval: 60_000,
  })
}

/** Tín hiệu AI trang chủ (dự đoán còn hiệu lực chênh lệch mạnh nhất); enabled = false khi chưa đăng nhập. */
export function useSignals(limit: number, enabled: boolean) {
  return useQuery({
    queryKey: marketKeys.signals(limit),
    queryFn: () => getSignals(limit),
    enabled,
    refetchInterval: 60_000,
  })
}

/** Kiểm chứng dự đoán 7 ngày qua của 1 mã; enabled = false khi chưa đăng nhập. */
export function usePredictionAccuracy(ticker: string, enabled: boolean) {
  return useQuery({
    queryKey: marketKeys.accuracy(ticker),
    queryFn: () => getPredictionAccuracy(ticker),
    enabled,
    refetchInterval: 5 * 60_000,
  })
}

/** Biến động bất thường gần nhất trên toàn thị trường (công khai). */
export function useAnomalies(limit: number) {
  return useQuery({
    queryKey: marketKeys.anomalies(limit),
    queryFn: () => getAnomalies(limit),
    refetchInterval: 60_000,
  })
}

/** Hồ sơ rủi ro của mã; null nếu chưa tính (backend trả 404) - không coi là lỗi. */
export function useRisk(ticker: string) {
  return useQuery({
    queryKey: marketKeys.risk(ticker),
    queryFn: async () => {
      try {
        return await getRisk(ticker)
      } catch (error) {
        if (error instanceof ApiError && error.status === 404) return null
        throw error
      }
    },
    staleTime: 10 * 60_000,
  })
}
