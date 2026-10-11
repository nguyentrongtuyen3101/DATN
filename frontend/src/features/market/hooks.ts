import { useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useRef } from 'react'

import { ApiError } from '@/lib/http'

import { getCandles, getIndicator, getLatestPrice, getPredictions } from './api'
import { subscribeLivePrice } from './live-feed'
import type { IndicatorType, LatestPrice, Timeframe } from './types'

export const marketKeys = {
  all: ['market'] as const,
  price: (ticker: string) => [...marketKeys.all, 'price', ticker] as const,
  candles: (ticker: string, timeframe: Timeframe, limit: number) =>
    [...marketKeys.all, 'candles', ticker, timeframe, limit] as const,
  indicator: (ticker: string, type: IndicatorType, timeframe: Timeframe, limit: number) =>
    [...marketKeys.all, 'indicator', ticker, type, timeframe, limit] as const,
  predictions: (ticker: string) => [...marketKeys.all, 'predictions', ticker] as const,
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

/** Dự đoán giá của ML service; enabled = false khi người dùng chưa đăng nhập. */
export function usePredictions(ticker: string, enabled: boolean) {
  return useQuery({
    queryKey: marketKeys.predictions(ticker),
    queryFn: () => getPredictions(ticker),
    enabled,
    // ML service dự đoán mỗi khi có nến 5 phút mới
    refetchInterval: 60_000,
  })
}
