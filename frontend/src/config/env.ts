// Đọc biến môi trường một chỗ duy nhất; thiếu biến bắt buộc thì báo lỗi ngay lúc khởi động
// thay vì lỗi khó hiểu khi bấm đăng nhập.

function required(key: keyof ImportMetaEnv): string {
  const value = import.meta.env[key]
  if (!value) {
    throw new Error(`Thiếu biến môi trường ${key} - xem frontend/.env.example`)
  }
  return value
}

export const env = {
  entraClientId: required('VITE_ENTRA_CLIENT_ID'),
  entraAuthority: required('VITE_ENTRA_AUTHORITY'),
  apiScope: required('VITE_API_SCOPE'),
  apiBaseUrl: import.meta.env.VITE_API_BASE_URL || '/api/v1',
} as const
