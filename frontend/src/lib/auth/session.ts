import { EventType, InteractionRequiredAuthError, type AccountInfo } from '@azure/msal-browser'

import { loginRequest, msalInstance } from './msal'

/**
 * Khởi tạo MSAL trước khi render: xử lý kết quả redirect từ trang đăng nhập Entra
 * và chọn tài khoản đang hoạt động (app chỉ cho 1 tài khoản đăng nhập cùng lúc).
 */
export async function initAuth(): Promise<void> {
  await msalInstance.initialize()

  const result = await msalInstance.handleRedirectPromise()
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

export function getActiveAccount(): AccountInfo | null {
  return msalInstance.getActiveAccount()
}

export function login(): Promise<void> {
  return msalInstance.loginRedirect(loginRequest)
}

export function logout(): Promise<void> {
  return msalInstance.logoutRedirect({ account: getActiveAccount() })
}

/**
 * Access token để gọi backend; null nếu chưa đăng nhập (Guest - API công khai vẫn gọi được).
 * MSAL tự dùng cache / refresh token. Chỉ khi phiên hết hạn hẳn mới chuyển sang trang đăng nhập.
 */
export async function getAccessToken(): Promise<string | null> {
  const account = getActiveAccount()
  if (!account) return null

  try {
    const result = await msalInstance.acquireTokenSilent({ ...loginRequest, account })
    return result.accessToken
  } catch (error) {
    if (error instanceof InteractionRequiredAuthError) {
      await msalInstance.acquireTokenRedirect({ ...loginRequest, account })
    }
    throw error
  }
}
