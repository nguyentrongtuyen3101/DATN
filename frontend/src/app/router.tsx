import { createBrowserRouter } from 'react-router'

import { RequireRole } from '@/features/auth'
import { AccountPage } from '@/pages/account-page'
import { AdminPage } from '@/pages/admin-page'
import { ForgotPasswordPage, LoginPage, RegisterPage } from '@/pages/auth-pages'
import { ErrorPage } from '@/pages/error-page'
import { HomePage } from '@/pages/home-page'
import { NotFoundPage } from '@/pages/not-found-page'
import { SymbolDetailPage } from '@/pages/symbol-detail-page'

import { setAuthNavigator } from '@/lib/auth'

import { AuthLayout } from './layouts/auth-layout'
import { MainLayout } from './layouts/main-layout'

// Quyền truy cập theo route (Guest = không bọc RequireRole). Backend vẫn tự kiểm tra quyền ở từng API.
export const router = createBrowserRouter([
  {
    element: <MainLayout />,
    errorElement: <ErrorPage />,
    children: [
      { index: true, element: <HomePage /> },
      // Guest xem được giá + nến; chỉ báo kỹ thuật trong trang tự ẩn với Guest
      { path: 'symbols/:ticker', element: <SymbolDetailPage /> },
      {
        path: 'account',
        element: (
          <RequireRole role="user">
            <AccountPage />
          </RequireRole>
        ),
      },
      {
        path: 'admin',
        element: (
          <RequireRole role="admin">
            <AdminPage />
          </RequireRole>
        ),
      },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
  // Đăng nhập / đăng ký / quên mật khẩu: form tự code (API native của Entra), khung chia đôi màn hình
  {
    element: <AuthLayout />,
    errorElement: <ErrorPage />,
    children: [
      { path: 'login', element: <LoginPage /> },
      { path: 'register', element: <RegisterPage /> },
      { path: 'forgot-password', element: <ForgotPasswordPage /> },
    ],
  },
])

// login() / phiên hết hạn mở trang /login trong SPA thay vì tải lại cả trang
setAuthNavigator((to) => void router.navigate(to))
