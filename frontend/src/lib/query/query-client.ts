import { QueryClient } from '@tanstack/react-query'

import { ApiError } from '@/lib/http'

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // Lỗi phía client (400 sai tham số, 401, 403, 404) thử lại vô ích; chỉ thử lại lỗi mạng / 5xx
      retry: (failureCount, error) => {
        if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false
        return failureCount < 2
      },
      staleTime: 30_000,
    },
  },
})
