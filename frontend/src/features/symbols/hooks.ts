import { useQuery } from '@tanstack/react-query'

import { getSymbols } from './api'
import type { SymbolFilter } from './types'

export const symbolKeys = {
  all: ['symbols'] as const,
  list: (filter: SymbolFilter) => [...symbolKeys.all, 'list', filter] as const,
}

export function useSymbols(filter: SymbolFilter = {}) {
  return useQuery({
    queryKey: symbolKeys.list(filter),
    queryFn: () => getSymbols(filter),
    // Danh sách mã chỉ đổi mỗi sáng (Data_Collector đồng bộ lúc 8h) -> cache lâu
    staleTime: 10 * 60_000,
  })
}
