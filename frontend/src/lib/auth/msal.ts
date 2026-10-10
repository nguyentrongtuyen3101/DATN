import { BrowserCacheLocation, PublicClientApplication } from '@azure/msal-browser'

import { env } from '@/config/env'

export const msalInstance = new PublicClientApplication({
  auth: {
    clientId: env.entraClientId,
    authority: env.entraAuthority,
    // ciamlogin.com không nằm trong danh sách authority mặc định của MSAL -> khai báo tin cậy
    knownAuthorities: [new URL(env.entraAuthority).hostname],
    // Phải khớp redirect URI kiểu SPA đã đăng ký trên Entra (http://localhost:5173)
    redirectUri: window.location.origin,
    postLogoutRedirectUri: window.location.origin,
  },
  cache: {
    // Giữ đăng nhập khi mở tab mới / tải lại trang
    cacheLocation: BrowserCacheLocation.LocalStorage,
  },
})

// Xin luôn scope API lúc đăng nhập để access token gọi backend có sẵn ngay sau khi quay về
export const loginRequest = { scopes: [env.apiScope] }
