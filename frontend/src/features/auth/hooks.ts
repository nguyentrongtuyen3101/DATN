import { useAccount, useIsAuthenticated } from '@azure/msal-react'
import { useQuery } from '@tanstack/react-query'

import { getMe } from './api'
import type { Role } from './types'

export const authKeys = {
  me: ['auth', 'me'] as const,
}

/**
 * Người dùng hiện tại: trạng thái đăng nhập lấy từ MSAL, role lấy từ backend (/me) vì
 * role lưu ở DB chứ không nằm trong token. Ẩn/hiện UI theo role chỉ để tiện dụng -
 * chặn quyền thật nằm ở backend.
 */
export function useCurrentUser() {
  const isAuthenticated = useIsAuthenticated()
  const account = useAccount()

  const me = useQuery({
    queryKey: authKeys.me,
    queryFn: getMe,
    enabled: isAuthenticated,
    staleTime: 5 * 60_000,
  })

  const roles = me.data?.roles ?? []

  return {
    isAuthenticated,
    // Tên hiển thị + email lấy từ ID token (backend không lưu thông tin cá nhân)
    displayName: account?.name || account?.username || '',
    email: account?.username ?? '',
    user: me.data,
    roles,
    isLoading: isAuthenticated && me.isPending,
    error: me.error,
    // Phân cấp giống backend: admin dùng được mọi chức năng của user
    hasRole: (role: Role) => roles.includes(role) || roles.includes('admin'),
  }
}
