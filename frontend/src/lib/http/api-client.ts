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
 * Gọi backend: tự gắn access token nếu đã đăng nhập, bóc envelope và trả về phần data.
 * Lỗi (HTTP hoặc success=false) luôn ném ApiError: message lấy từ backend nếu có,
 * không thì dùng thông báo theo ngôn ngữ đang chọn.
 */
type RequestOptions = {
  params?: QueryParams
  /** Gửi dạng JSON */
  json?: unknown
}

/** fetch tới backend kèm access token (nếu đã đăng nhập); lỗi mạng -> ApiError status 0. */
async function send(method: string, path: string, options: RequestOptions = {}): Promise<Response> {
  const url = new URL(env.apiBaseUrl + path, window.location.origin)
  for (const [key, value] of Object.entries(options.params ?? {})) {
    if (value !== undefined && value !== '') url.searchParams.set(key, String(value))
  }

  const headers: Record<string, string> = { Accept: 'application/json' }
  const token = await getAccessToken()
  if (token) headers.Authorization = `Bearer ${token}`
  let body: BodyInit | undefined
  if (options.json !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(options.json)
  }

  try {
    return await fetch(url, { method, headers, body })
  } catch {
    throw new ApiError(0, i18n.t('errors.network'))
  }
}

async function apiRequest<T>(method: string, path: string, options?: RequestOptions): Promise<T> {
  const response = await send(method, path, options)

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

export const apiGet = <T>(path: string, params?: QueryParams) =>
  apiRequest<T>('GET', path, { params })
export const apiPut = <T>(path: string) => apiRequest<T>('PUT', path)
export const apiPatch = <T>(path: string, json: unknown) => apiRequest<T>('PATCH', path, { json })
export const apiDelete = <T>(path: string) => apiRequest<T>('DELETE', path)
