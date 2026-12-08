import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, loadEnv } from 'vite'

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  // https://<tenant>.ciamlogin.com/<tenant-id> - đích của proxy /auth-api (API đăng nhập native của Entra)
  const authority = loadEnv(mode, process.cwd(), 'VITE_').VITE_ENTRA_AUTHORITY
  const authorityUrl = authority ? new URL(authority) : null

  return {
    plugins: [react(), tailwindcss()],
    resolve: {
      alias: { '@': path.resolve(import.meta.dirname, 'src') },
    },
    server: {
      // Cổng phải khớp redirect URI đã đăng ký trên Entra (http://localhost:25173) -> không tự nhảy cổng khác
      port: 25173,
      strictPort: true,
      // Gọi /api cùng origin rồi Vite chuyển tiếp sang backend Go -> không cần cấu hình CORS
      proxy: {
        '/api': 'http://localhost:28080',
        // API đăng nhập native của Entra không hỗ trợ CORS -> trình duyệt gọi cùng origin, Vite chuyển tiếp
        ...(authorityUrl && {
          '/auth-api': {
            target: authorityUrl.origin,
            changeOrigin: true,
            rewrite: (p: string) =>
              p.replace(/^\/auth-api/, authorityUrl.pathname.replace(/\/$/, '')),
            // Giống nginx: bỏ Origin để refresh token của đăng nhập native không bị coi là đổi cross-origin
            configure: (proxy) => proxy.on('proxyReq', (req) => req.removeHeader('origin')),
          },
        }),
      },
    },
  }
})
