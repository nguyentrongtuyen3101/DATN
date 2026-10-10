import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'

import { App } from '@/app/app'
import { initAuth } from '@/lib/auth'
// Khởi tạo i18n + giao diện sáng / tối trước khi render
import '@/lib/i18n'
import '@/lib/theme'

import './index.css'

// MSAL phải xử lý xong kết quả redirect từ Entra trước khi render, nếu không app sẽ
// hiển thị trạng thái "chưa đăng nhập" thoáng qua rồi mới cập nhật.
await initAuth()

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <App />
  </StrictMode>,
)
