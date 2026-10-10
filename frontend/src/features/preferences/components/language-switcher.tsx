import { CN, GB, VN } from 'country-flag-icons/react/3x2'
import { Check } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { SUPPORTED_LANGUAGES, useLanguage, type Language } from '@/lib/i18n'

// Cờ SVG thay vì emoji: Windows không hiển thị emoji cờ (chỉ hiện chữ "VN", "GB").
// Tiếng Anh dùng cờ Anh (GB) - đổi sang US ở đây nếu muốn.
const FLAGS: Record<Language, typeof VN> = { vi: VN, en: GB, zh: CN }

function Flag({ language }: { language: Language }) {
  const Icon = FLAGS[language]
  // Chỉ để trang trí: tên ngôn ngữ đã có ở aria-label / chữ bên cạnh
  return (
    <Icon aria-hidden className="ring-border size-auto h-3.5 w-5 shrink-0 rounded-[2px] ring-1" />
  )
}

export function LanguageSwitcher() {
  const { t } = useTranslation()
  const { language, setLanguage } = useLanguage()

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={`${t('preferences.language')}: ${t(`preferences.languages.${language}`)}`}
          title={t('preferences.language')}
        >
          <Flag language={language} />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-44">
        <DropdownMenuLabel className="text-muted-foreground text-xs font-normal">
          {t('preferences.language')}
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        {SUPPORTED_LANGUAGES.map((lng) => (
          <DropdownMenuItem key={lng} onSelect={() => setLanguage(lng)}>
            <Flag language={lng} />
            <span className="flex-1">{t(`preferences.languages.${lng}`)}</span>
            {lng === language && <Check className="text-brand" />}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
