// Khớp handler.UserResponse / SystemStatusResponse của backend_core
import type { Role } from '@/features/auth'
import type { AssetType } from '@/features/symbols'

export type AdminUser = {
  id: string
  entraOid: string
  // Tên / email lấy từ Entra (Microsoft Graph) mỗi lần xem, không lưu trong DB; rỗng nếu không tra được
  displayName: string
  email: string
  avatarId: string
  roles: Role[]
  watchlistItems: number
}

export type AdminUserList = {
  users: AdminUser[]
  directoryConfigured: boolean // đã cấu hình Microsoft Graph chưa
  directoryError?: string
}

export type SymbolCount = { assetType: AssetType; active: number; tracked: number }

export type DataStats = {
  symbols: SymbolCount[]
  ticksLastMinute: number
  latestTickAt: string | null
  predictionsLastHour: number
  databaseBytes: number
}

export type QueueStatus = { name: string; messages: number; consumers: number; error?: string }

export type ServiceStatus = {
  name: string
  url: string
  up: boolean
  latencyMs: number
  detail?: Record<string, unknown>
  error?: string
}

export type SystemStatus = {
  checkedAt: string
  startedAt: string
  liveClients: number
  liveTickers: number
  data: DataStats | null
  dataError?: string
  queues: QueueStatus[]
  services: ServiceStatus[]
}

// Khớp handler.UserStatsResponse - phân bố người dùng theo hồ sơ trên Entra; key "unknown" = chưa điền
export type StatBucket = { key: string; count: number }

export type UserStats = {
  totalUsers: number
  profilesFound: number
  directoryConfigured: boolean
  directoryError?: string
  gender: StatBucket[]
  ageGroups: StatBucket[]
  cities: StatBucket[]
  markets: StatBucket[]
  experiences: StatBucket[]
  risks: StatBucket[]
  emailOptIn: number
}
