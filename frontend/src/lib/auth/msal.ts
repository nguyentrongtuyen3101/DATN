import { BrowserCacheLocation } from '@azure/msal-browser'
import { CustomAuthPublicClientApplication } from '@azure/msal-browser/custom-auth'

import { env } from '@/config/env'

/**
 * Đường dẫn proxy tới API đăng nhập native của Entra (https://<tenant>.ciamlogin.com/<tenant-id>).
 * API này không hỗ trợ CORS nên trình duyệt gọi cùng origin, Vite (dev) / nginx (Docker) chuyển tiếp sang Entra.
 */
export const AUTH_API_PROXY_PATH = '/auth-api'

/**
 * MSAL bản "custom auth": form đăng nhập / đăng ký / quên mật khẩu tự vẽ trong app (gọi API native của Entra),
 * vẫn là PublicClientApplication đầy đủ -> loginRedirect (Google), acquireTokenSilent, logout dùng như cũ.
 * Tạo bất đồng bộ (create() tự initialize) -> top-level await, main.tsx đã chờ module này trước khi render.
 */
export const msalInstance = await CustomAuthPublicClientApplication.create({
  auth: {
    clientId: env.entraClientId,
    authority: env.entraAuthority,
    // ciamlogin.com không nằm trong danh sách authority mặc định của MSAL -> khai báo tin cậy
    knownAuthorities: [new URL(env.entraAuthority).hostname],
    // Phải khớp redirect URI kiểu SPA đã đăng ký trên Entra (http://localhost:25173)
    redirectUri: window.location.origin,
    postLogoutRedirectUri: window.location.origin,
  },
  cache: {
    // Giữ đăng nhập khi mở tab mới / tải lại trang
    cacheLocation: BrowserCacheLocation.LocalStorage,
  },
  customAuth: {
    authApiProxyUrl: new URL(AUTH_API_PROXY_PATH, window.location.origin).href,
    // "redirect": Entra báo khi tài khoản cần bước chỉ làm được trên trang của Entra (vd. tài khoản Google)
    challengeTypes: ['password', 'oob', 'redirect'],
  },
})

// Xin luôn scope API lúc đăng nhập để access token gọi backend có sẵn ngay sau khi quay về
export const loginRequest = { scopes: [env.apiScope] }
