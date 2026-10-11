import { createBrowserRouter } from 'react-router'

import { RequireRole } from '@/features/auth'
import { AccountPage } from '@/pages/account-page'
import { AdminPage } from '@/pages/admin-page'
import { ErrorPage } from '@/pages/error-page'
import { HomePage } from '@/pages/home-page'
import { NotFoundPage } from '@/pages/not-found-page'
import { SymbolDetailPage } from '@/pages/symbol-detail-page'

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
])
