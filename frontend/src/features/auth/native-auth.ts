import type { AccountInfo } from '@azure/msal-browser'
import type { CustomAuthError } from '@azure/msal-browser/custom-auth'

import { completeSignIn, loginRequest, msalInstance, safeReturnTo } from '@/lib/auth'

/**
 * Scope xin khi đăng nhập bằng form. SDK native gửi ĐÚNG danh sách này (không tự thêm như loginRedirect):
 * thiếu openid / profile thì Entra không trả ID token -> SDK không tạo được tài khoản (token 200 nhưng báo lỗi);
 * thiếu offline_access thì không có refresh token. Kèm scope API để có sẵn access token gọi backend.
 */
export const SIGN_IN_SCOPES = ['openid', 'profile', 'offline_access', ...loginRequest.scopes]

/** Mật khẩu theo chính sách của Entra: 8-256 ký tự, đủ 3 trong 4 nhóm (hoa, thường, số, ký hiệu). */
export function isStrongPassword(password: string): boolean {
  if (password.length < 8 || password.length > 256) return false
  const groups = [/[a-z]/, /[A-Z]/, /\d/, /[^a-zA-Z\d]/].filter((re) => re.test(password))
  return groups.length >= 3
}

export const AUTH_ERROR_KEYS = [
  'auth.errors.userNotFound',
  'auth.errors.wrongPassword',
  'auth.errors.invalidEmail',
  'auth.errors.userExists',
  'auth.errors.weakPassword',
  'auth.errors.passwordMismatch',
  'auth.errors.invalidCode',
  'auth.errors.expired',
  'auth.errors.resetRequired',
  'auth.errors.useMicrosoft',
  'auth.errors.attributes',
  'auth.errors.notConfigured',
  'auth.errors.network',
  'auth.errors.generic',
] as const
export type AuthErrorKey = (typeof AUTH_ERROR_KEYS)[number]

/** Phần chung của các lớp lỗi theo bước (SignInError, SignUpError...) - SDK không export lớp gốc. */
type NativeAuthError = {
  errorData: CustomAuthError
  isTokenExpired(): boolean
  isRedirectRequired(): boolean
}

/** Lỗi cần chuyển sang trang đăng nhập của Entra (tài khoản cần bước mà form không làm được). */
export function needsRedirect(error: NativeAuthError | undefined): boolean {
  return !!error?.isRedirectRequired()
}

// Các lớp lỗi của SDK có bộ hàm isXxx() khác nhau theo từng bước -> gọi nếu lớp đó có
function check(error: object, method: string): boolean {
  const fn = (error as Record<string, unknown>)[method]
  return typeof fn === 'function' && Boolean(fn.call(error))
}

/** Đổi lỗi của SDK native auth thành khoá câu thông báo (i18n). */
export function authErrorKey(
  error: NativeAuthError | undefined,
  flow: 'signIn' | 'signUp' | 'reset',
): AuthErrorKey {
  if (!error) return 'auth.errors.generic'
  const code = error.errorData?.error
  if (check(error, 'isUserNotFound')) return 'auth.errors.userNotFound'
  if (check(error, 'isPasswordIncorrect')) return 'auth.errors.wrongPassword'
  if (check(error, 'isInvalidUsername')) return 'auth.errors.invalidEmail'
  if (check(error, 'isUserAlreadyExists')) return 'auth.errors.userExists'
  // Đăng nhập: isInvalidPassword = sai mật khẩu; đăng ký / đặt lại: mật khẩu mới không đạt chính sách
  if (check(error, 'isInvalidPassword'))
    return flow === 'signIn' ? 'auth.errors.wrongPassword' : 'auth.errors.weakPassword'
  if (check(error, 'isInvalidCode')) return 'auth.errors.invalidCode'
  if (check(error, 'isPasswordResetRequired')) return 'auth.errors.resetRequired'
  if (check(error, 'isMissingRequiredAttributes') || check(error, 'isAttributesValidationFailed'))
    return 'auth.errors.attributes'
  if (error.isTokenExpired()) return 'auth.errors.expired'
  if (error.isRedirectRequired()) return 'auth.errors.useMicrosoft'
  // App chưa bật "native authentication" / "public client flows" trên Entra
  if (code === 'invalid_client' || code === 'unauthorized_client')
    return 'auth.errors.notConfigured'
  if (code === 'http_error' || code === 'no_network_connectivity') return 'auth.errors.network'
  // Lỗi chưa phân loại: ghi chi tiết ra console để còn biết Entra / SDK báo gì
  console.error('[auth]', error.errorData)
  return 'auth.errors.generic'
}

/**
 * Đăng nhập xong (form): đặt tài khoản đang hoạt động rồi về trang trước đó.
 * Tải lại trang thay vì chuyển trong SPA: dọn sạch cache dữ liệu đang giữ theo trạng thái Guest.
 */
export function finishSignIn(account: AccountInfo, returnTo: string | null) {
  completeSignIn(account)
  window.location.replace(safeReturnTo(returnTo))
}

/** Dự phòng: mở trang đăng nhập của Entra (điền sẵn email) khi form không xử lý được tài khoản này. */
export function signInOnEntraPage(email: string, returnTo: string | null) {
  return msalInstance.loginRedirect({
    ...loginRequest,
    loginHint: email || undefined,
    redirectStartPage: new URL(safeReturnTo(returnTo), window.location.origin).href,
  })
}
