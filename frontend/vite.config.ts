import path from 'node:path'
import tailwindcss from '@tailwindcss/vite'
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: { '@': path.resolve(import.meta.dirname, 'src') },
  },
  server: {
    // Cổng phải khớp redirect URI đã đăng ký trên Entra (http://localhost:5173) -> không tự nhảy cổng khác
    port: 5173,
    strictPort: true,
    // Gọi /api cùng origin rồi Vite chuyển tiếp sang backend Go -> không cần cấu hình CORS
    proxy: {
      '/api': 'http://localhost:8080',
    },
  },
})
