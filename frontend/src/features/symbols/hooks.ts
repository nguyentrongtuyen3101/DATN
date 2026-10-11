import { useQuery } from '@tanstack/react-query'

import { getSymbols, getTopSymbols } from './api'
import type { SymbolFilter } from './types'

export const symbolKeys = {
  all: ['symbols'] as const,
  list: (filter: SymbolFilter) => [...symbolKeys.all, 'list', filter] as const,
  top: (assetType: string, limit: number) => [...symbolKeys.all, 'top', assetType, limit] as const,
}

export function useSymbols(filter: SymbolFilter = {}) {
  return useQuery({
    queryKey: symbolKeys.list(filter),
    queryFn: () => getSymbols(filter),
    // Danh sách mã chỉ đổi mỗi sáng (Data_Collector đồng bộ lúc 8h) -> cache lâu
    staleTime: 10 * 60_000,
  })
}

/** Top mã theo giá trị giao dịch phiên gần nhất - đổi dần trong phiên nên làm mới mỗi 5 phút. */
export function useTopSymbols(assetType: 'stock' | 'crypto', limit: number) {
  return useQuery({
    queryKey: symbolKeys.top(assetType, limit),
    queryFn: () => getTopSymbols(assetType, limit),
    staleTime: 60_000,
    refetchInterval: 5 * 60_000,
  })
}
