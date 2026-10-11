import type { MarketSymbol } from '@/features/symbols'
import { apiDelete, apiGet, apiPut } from '@/lib/http'

// Thêm / bỏ đều trả về danh sách mới (backend handler.WatchlistHandler)
export const getWatchlist = () => apiGet<MarketSymbol[]>('/me/watchlist')
export const addToWatchlist = (ticker: string) =>
  apiPut<MarketSymbol[]>(`/me/watchlist/${encodeURIComponent(ticker)}`)
export const removeFromWatchlist = (ticker: string) =>
  apiDelete<MarketSymbol[]>(`/me/watchlist/${encodeURIComponent(ticker)}`)
