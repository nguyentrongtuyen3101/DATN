import { env } from '@/config/env'
import { getAccessToken } from '@/lib/auth'
import { i18n } from '@/lib/i18n'

export type FieldError = { field: string; message: string }

// Khớp response.Envelope của backend_core: mọi response (thành công lẫn lỗi) đều có dạng này
type Envelope<T> = {
  success: boolean
  message: string
  data: T
  errors: FieldError[] | null
  timestamp: string
}

export class ApiError extends Error {
  readonly status: number
  readonly fieldErrors: FieldError[]

  constructor(status: number, message: string, fieldErrors: FieldError[] = []) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.fieldErrors = fieldErrors
  }
}

export type QueryParams = Record<string, string | number | undefined>

/**
 * GET tới backend: tự gắn access token nếu đã đăng nhập, bóc envelope và trả về phần data.
 * Lỗi (HTTP hoặc success=false) luôn ném ApiError: message lấy từ backend nếu có,
 * không thì dùng thông báo theo ngôn ngữ đang chọn.
 */
export async function apiGet<T>(path: string, params?: QueryParams): Promise<T> {
  const url = new URL(env.apiBaseUrl + path, window.location.origin)
  for (const [key, value] of Object.entries(params ?? {})) {
    if (value !== undefined && value !== '') url.searchParams.set(key, String(value))
  }

  const headers: Record<string, string> = { Accept: 'application/json' }
  const token = await getAccessToken()
  if (token) headers.Authorization = `Bearer ${token}`

  let response: Response
  try {
    response = await fetch(url, { headers })
  } catch {
    throw new ApiError(0, i18n.t('errors.network'))
  }

  const body = (await response.json().catch(() => null)) as Envelope<T> | null
  if (!response.ok || !body?.success) {
    throw new ApiError(
      response.status,
      body?.message || i18n.t('errors.server', { status: response.status }),
      body?.errors ?? [],
    )
  }
  return body.data
}
