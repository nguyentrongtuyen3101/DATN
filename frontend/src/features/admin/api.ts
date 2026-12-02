import type { Role } from '@/features/auth'
import { apiDelete, apiGet, apiPut } from '@/lib/http'

import type { AdminUser, AdminUserList, MLStatus, SystemStatus, UserStats } from './types'

export const getAdminUsers = () => apiGet<AdminUserList>('/admin/users')
export const getSystemStatus = () => apiGet<SystemStatus>('/admin/system')

const rolePath = (userId: string, role: Role) =>
  `/admin/users/${encodeURIComponent(userId)}/roles/${role}`
export const grantRole = (userId: string, role: Role) => apiPut<AdminUser>(rolePath(userId, role))
export const revokeRole = (userId: string, role: Role) =>
  apiDelete<AdminUser>(rolePath(userId, role))
export const getUserStats = () => apiGet<UserStats>('/admin/user-stats')
export const getMLStatus = () => apiGet<MLStatus>('/admin/ml')
