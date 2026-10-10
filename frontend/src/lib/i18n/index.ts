import i18n from 'i18next'
import LanguageDetector from 'i18next-browser-languagedetector'
import { initReactI18next, useTranslation } from 'react-i18next'

import en from '@/locales/en/translation.json'
import vi from '@/locales/vi/translation.json'
import zh from '@/locales/zh/translation.json'

export const SUPPORTED_LANGUAGES = ['vi', 'en', 'zh'] as const
export type Language = (typeof SUPPORTED_LANGUAGES)[number]

// Locale cho Intl (định dạng số, giờ) tương ứng từng ngôn ngữ giao diện
const INTL_LOCALES: Record<Language, string> = { vi: 'vi-VN', en: 'en-US', zh: 'zh-CN' }

function toLanguage(lng: string | undefined): Language {
  return SUPPORTED_LANGUAGES.find((l) => l === lng) ?? 'vi'
}

void i18n
  .use(LanguageDetector)
  .use(initReactI18next)
  .init({
    resources: { vi: { translation: vi }, en: { translation: en }, zh: { translation: zh } },
    supportedLngs: SUPPORTED_LANGUAGES,
    fallbackLng: 'vi',
    // zh-CN, en-US... của trình duyệt quy về zh, en
    load: 'languageOnly',
    interpolation: { escapeValue: false }, // React đã tự escape
    detection: {
      order: ['localStorage', 'navigator'],
      lookupLocalStorage: 'orcavision-language',
      caches: ['localStorage'],
    },
  })

// <html lang> theo ngôn ngữ đang chọn (trình đọc màn hình, font fallback, dịch tự động của trình duyệt)
const syncHtmlLang = (lng: string) => document.documentElement.setAttribute('lang', toLanguage(lng))
syncHtmlLang(i18n.resolvedLanguage ?? 'vi')
i18n.on('languageChanged', syncHtmlLang)

export function useLanguage() {
  const { i18n: instance } = useTranslation()
  const language = toLanguage(instance.resolvedLanguage)
  return {
    language,
    intlLocale: INTL_LOCALES[language],
    setLanguage: (lng: Language) => void instance.changeLanguage(lng),
  }
}

export { i18n }
