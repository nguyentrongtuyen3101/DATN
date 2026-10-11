import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import { useCurrentUser } from '@/features/auth'
import type { MarketSymbol } from '@/features/symbols'

import { addToWatchlist, getWatchlist, removeFromWatchlist } from './api'

export const watchlistKeys = {
  all: ['watchlist'] as const,
}

/** Danh sách yêu thích của người dùng đang đăng nhập (Guest: không gọi API, data = undefined). */
export function useWatchlist() {
  const { hasRole } = useCurrentUser()
  return useQuery({
    queryKey: watchlistKeys.all,
    queryFn: getWatchlist,
    enabled: hasRole('user'),
    staleTime: 5 * 60_000,
  })
}

/**
 * Thêm / bỏ 1 mã. Cập nhật giao diện ngay (lạc quan), API trả về danh sách mới thì thay bằng bản đó,
 * lỗi (vd vượt giới hạn 30 mã) thì quay lại danh sách cũ.
 */
export function useToggleWatchlist() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ symbol, watched }: { symbol: MarketSymbol; watched: boolean }) =>
      watched ? removeFromWatchlist(symbol.ticker) : addToWatchlist(symbol.ticker),
    onMutate: async ({ symbol, watched }) => {
      await queryClient.cancelQueries({ queryKey: watchlistKeys.all })
      const previous = queryClient.getQueryData<MarketSymbol[]>(watchlistKeys.all)
      queryClient.setQueryData<MarketSymbol[]>(watchlistKeys.all, (list = []) =>
        watched ? list.filter((s) => s.ticker !== symbol.ticker) : [...list, symbol],
      )
      return { previous }
    },
    onError: (_error, _vars, context) => {
      queryClient.setQueryData(watchlistKeys.all, context?.previous)
    },
    onSuccess: (list) => {
      queryClient.setQueryData(watchlistKeys.all, list)
    },
  })
}
