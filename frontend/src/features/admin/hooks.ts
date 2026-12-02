import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'

import type { Role } from '@/features/auth'

import {
  getAdminUsers,
  getMLStatus,
  getSystemStatus,
  getUserStats,
  grantRole,
  revokeRole,
} from './api'
import type { AdminUserList } from './types'

export const adminKeys = {
  users: ['admin', 'users'] as const,
  system: ['admin', 'system'] as const,
  stats: ['admin', 'user-stats'] as const,
  ml: ['admin', 'ml'] as const,
}

/** Thống kê người dùng (đọc hồ sơ trên Entra - backend đệm 10 phút). */
export function useUserStats() {
  return useQuery({ queryKey: adminKeys.stats, queryFn: getUserStats })
}

export function useAdminUsers() {
  return useQuery({ queryKey: adminKeys.users, queryFn: getAdminUsers })
}

/** Trạng thái hệ thống, tự làm mới mỗi 10 giây khi đang mở trang. */
export function useSystemStatus() {
  return useQuery({ queryKey: adminKeys.system, queryFn: getSystemStatus, refetchInterval: 10_000 })
}

/** Cấp / thu 1 role; API trả về người dùng sau khi đổi -> thay vào danh sách đang có. */
export function useSetUserRole() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ userId, role, enabled }: { userId: string; role: Role; enabled: boolean }) =>
      enabled ? grantRole(userId, role) : revokeRole(userId, role),
    onSuccess: (user) => {
      queryClient.setQueryData<AdminUserList>(
        adminKeys.users,
        (list) => list && { ...list, users: list.users.map((u) => (u.id === user.id ? user : u)) },
      )
    },
  })
}

/** Tình trạng mô hình AI, tự làm mới mỗi phút khi đang mở trang. */
export function useMLStatus() {
  return useQuery({ queryKey: adminKeys.ml, queryFn: getMLStatus, refetchInterval: 60_000 })
}
