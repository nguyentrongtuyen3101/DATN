import {
  BrowserAuthError,
  BrowserAuthErrorCodes,
  CacheLookupPolicy,
  EventType,
  InteractionRequiredAuthError,
  type AccountInfo,
} from '@azure/msal-browser'

import { loginRequest, msalInstance } from './msal'

/** Trang đăng nhập tự code của app (route /login). */
export const LOGIN_PATH = '/login'

/**
 * Khởi tạo trước khi render: xử lý kết quả redirect khi quay về từ Google (qua Entra)
 * và chọn tài khoản đang hoạt động (app chỉ cho 1 tài khoản đăng nhập cùng lúc).
 */
export async function initAuth(): Promise<void> {
  const result = await msalInstance.handleRedirectPromise()
  // Vừa đăng nhập qua trang Entra (Google) -> token kiểu SPA, gia hạn theo cách thường
  if (result?.account) setNativeAccount(null)
  const account = result?.account ?? msalInstance.getAllAccounts()[0]
  if (account) msalInstance.setActiveAccount(account)

  msalInstance.addEventCallback((event) => {
    if (
      event.eventType === EventType.LOGIN_SUCCESS &&
      event.payload &&
      'account' in event.payload
    ) {
      msalInstance.setActiveAccount(event.payload.account as AccountInfo)
    }
  })
}

/*
 * Tài khoản đăng nhập bằng form (API native) nhận refresh token kiểu "public client": Entra KHÔNG cho trình duyệt
 * dùng nó gọi thẳng sang ciamlogin.com (AADSTS9002326 - chỉ token kiểu SPA mới được đổi cross-origin).
 * -> Gia hạn qua SDK native (đi proxy /auth-api, proxy bỏ header Origin). Tài khoản đăng nhập qua trang Entra
 * (Google) có token kiểu SPA -> vẫn dùng acquireTokenSilent. Ghi nhớ cách đăng nhập theo homeAccountId.
 */
const NATIVE_ACCOUNT_KEY = 'orcavision-native-account'

function setNativeAccount(homeAccountId: string | null) {
  try {
    if (homeAccountId) localStorage.setItem(NATIVE_ACCOUNT_KEY, homeAccountId)
    else localStorage.removeItem(NATIVE_ACCOUNT_KEY)
  } catch {
    // Trình duyệt chặn localStorage: lần gia hạn sau tự nhận ra qua lỗi AADSTS9002326
  }
}

function isNativeAccount(account: AccountInfo): boolean {
  try {
    return localStorage.getItem(NATIVE_ACCOUNT_KEY) === account.homeAccountId
  } catch {
    return false
  }
}

export function getActiveAccount(): AccountInfo | null {
  return msalInstance.getActiveAccount()
}

// lib không phụ thuộc router: app đăng ký hàm chuyển trang (router.navigate), mặc định tải lại trang
let navigate: (to: string) => void = (to) => window.location.assign(to)

export function setAuthNavigator(fn: (to: string) => void) {
  navigate = fn
}

/** Đường dẫn hiện tại, dùng làm returnTo để đăng nhập xong quay lại đúng trang. */
function currentPath(): string {
  return window.location.pathname + window.location.search + window.location.hash
}

/** Chỉ nhận đường dẫn nội bộ ("/..."), chặn returnTo trỏ sang trang ngoài (open redirect). */
export function safeReturnTo(value: string | null | undefined): string {
  return value && value.startsWith('/') && !value.startsWith('//') ? value : '/'
}

export function loginPath(returnTo = currentPath(), reason?: 'expired'): string {
  const params = new URLSearchParams({ returnTo: safeReturnTo(returnTo) })
  if (reason) params.set('reason', reason)
  return `${LOGIN_PATH}?${params}`
}

/** Mở trang đăng nhập của app (thay cho chuyển sang trang Entra như trước). */
export function login(returnTo?: string): Promise<void> {
  navigate(loginPath(returnTo))
  return Promise.resolve()
}

/**
 * Đăng nhập Google: API native không hỗ trợ tài khoản liên kết (Google...) nên vẫn đi qua Entra,
 * domain_hint=Google bỏ qua trang chọn cách đăng nhập của Entra -> chuyển thẳng tới Google.
 */
export function loginWithGoogle(returnTo: string): Promise<void> {
  return msalInstance.loginRedirect({
    ...loginRequest,
    extraQueryParameters: { domain_hint: 'Google' },
    redirectStartPage: new URL(safeReturnTo(returnTo), window.location.origin).href,
  })
}

/** Đăng nhập bằng form xong: đặt tài khoản đang hoạt động (MsalProvider nhận sự kiện -> UI cập nhật). */
export function completeSignIn(account: AccountInfo) {
  redirecting = null
  setNativeAccount(account.homeAccountId)
  msalInstance.setActiveAccount(account)
}

export function logout(): Promise<void> {
  setNativeAccount(null)
  return msalInstance.logoutRedirect({ account: getActiveAccount() })
}

// Chuyển sang trang đăng nhập đúng 1 lần dù nhiều request cùng phát hiện phiên hết hạn
let redirecting: Promise<never> | null = null

function redirectToLogin(): Promise<never> {
  if (!redirecting) {
    navigate(loginPath(currentPath(), 'expired'))
    // Giữ request ở trạng thái đang tải thay vì hiện lỗi; đăng nhập lại thì completeSignIn mở khoá
    redirecting = new Promise<never>(() => {})
  }
  return redirecting
}

/**
 * Access token để gọi backend; null nếu chưa đăng nhập (Guest - API công khai vẫn gọi được).
 * Chỉ dùng token trong cache + refresh token, KHÔNG gia hạn ngầm bằng iframe ẩn: refresh token của SPA chỉ sống
 * 24 giờ, hết hạn thì iframe tới trang đăng nhập Entra bị treo ~10s rồi lỗi timed_out (cookie bên thứ 3 bị chặn)
 * -> mọi request đều chờ rồi lỗi. Phiên hết hạn thì mở trang đăng nhập của app.
 */
export async function getAccessToken(): Promise<string | null> {
  const account = getActiveAccount()
  if (!account) return null
  if (redirecting) return redirecting
  if (isNativeAccount(account)) return getNativeAccessToken()

  try {
    const result = await msalInstance.acquireTokenSilent({
      ...loginRequest,
      account,
      cacheLookupPolicy: CacheLookupPolicy.AccessTokenAndRefreshToken,
    })
    return result.accessToken
  } catch (error) {
    const expired =
      error instanceof InteractionRequiredAuthError ||
      (error instanceof BrowserAuthError && error.errorCode === BrowserAuthErrorCodes.timedOut)
    if (expired) return redirectToLogin()
    // Tài khoản đăng nhập bằng form nhưng chưa được ghi nhớ (đăng nhập trước bản sửa này) -> chuyển sang đường native
    if (error instanceof Error && error.message.includes('AADSTS9002326')) {
      setNativeAccount(account.homeAccountId)
      return getNativeAccessToken()
    }
    throw error
  }
}

// Lỗi gia hạn có nghĩa "phải đăng nhập lại" (refresh token hết hạn / bị thu hồi / không còn trong cache)
const RELOGIN_ERRORS =
  /invalid_grant|interaction_required|no_tokens_found|no_cached_account|refresh_token|login_required/i

/** Access token cho tài khoản đăng nhập bằng form: SDK native lấy từ cache, hết hạn thì gia hạn qua proxy. */
async function getNativeAccessToken(): Promise<string> {
  const current = msalInstance.getCurrentAccount()
  if (!current.data) return redirectToLogin()
  const result = await current.data.getAccessToken({
    forceRefresh: false,
    scopes: loginRequest.scopes,
  })
  if (result.data?.accessToken) return result.data.accessToken
  const detail = result.error?.errorData
  if (!detail || RELOGIN_ERRORS.test(`${detail.error} ${detail.errorDescription ?? ''}`)) {
    return redirectToLogin()
  }
  throw new Error(detail.errorDescription || detail.error)
}
