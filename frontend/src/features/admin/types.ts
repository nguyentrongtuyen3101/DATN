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

// Khớp handler.MLStatusResponse - theo dõi mô hình AI
export type MLHealth = 'good' | 'info' | 'warning' | 'critical'
export type MLAsset = 'crypto' | 'stock' | 'index'
export type TrainStatus = 'promoted' | 'kept_old' | 'not_enough_data' | 'failed'

export type MLModel = {
  modelName: string
  trainedAt: string
  horizon: number
  timeframe: string
  rows: number
  symbols: number
  dataFrom: string
  dataTo: string
  dataDays: number // số ngày thực sự có dữ liệu (0 = mô hình cũ chưa ghi)
  dirAcc: number | null
  dirBaseline: number | null // đúng chiều của cách đoán "luôn theo chiều chiếm đa số lúc train" - dirAcc phải vượt mức này
  skill: number | null
  coverage: number | null
  intervalWidth: number | null
  corr: number | null
  testSamples: number
  folds: {
    fold: number
    dirAcc: number | null
    dirBaseline: number | null
    skill: number | null
    coverage: number | null
    samples: number
  }[]
  topFeatures: { name: string; importance: number }[] // importance: tỉ lệ 0-1
}

export type MLRun = {
  id: number
  status: TrainStatus
  modelName: string | null
  startedAt: string
  finishedAt: string
  dirAcc: number | null
  skill: number | null
  coverage: number | null
  rows: number | null
  symbols: number | null
  message: string | null
}

export type MLWarning = {
  level: Exclude<MLHealth, 'good'>
  code: string
  params: Record<string, string | number>
}

export type MLAssetStatus = {
  asset: MLAsset
  health: MLHealth
  model: MLModel | null
  runs: MLRun[]
  activity: { lastPredictionAt: string | null; lastHour: number }
  warnings: MLWarning[]
}

export type MLStatus = { serviceError?: string; assets: MLAssetStatus[] }
