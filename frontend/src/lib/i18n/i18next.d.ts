import 'i18next'

import type vi from '@/locales/vi/translation.json'

// Tiếng Việt là bản gốc: mọi khoá dịch được TypeScript kiểm tra theo file này,
// gõ sai khoá sẽ báo lỗi lúc build. scripts/check-i18n.mjs kiểm tra en/zh đủ khoá như vi.
declare module 'i18next' {
  interface CustomTypeOptions {
    defaultNS: 'translation'
    resources: { translation: typeof vi }
  }
}
