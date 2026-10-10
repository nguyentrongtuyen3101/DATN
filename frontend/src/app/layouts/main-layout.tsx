import { useTranslation } from 'react-i18next'
import { NavLink, Outlet, ScrollRestoration } from 'react-router'

import { AccountMenu } from '@/features/auth'
import { LanguageSwitcher, ThemeToggle } from '@/features/preferences'
import { cn } from '@/lib/utils'

const navItems = [{ to: '/', labelKey: 'app.nav.market' }] as const

export function MainLayout() {
  const { t } = useTranslation()

  return (
    <div className="bg-background min-h-svh">
      <header className="bg-background/80 sticky top-0 z-20 border-b backdrop-blur-md">
        <div className="mx-auto flex h-14 max-w-[1440px] items-center gap-6 px-4">
          <NavLink to="/" className="flex shrink-0 items-center gap-2.5">
            {/* object-fill: kéo giãn ảnh vừa đúng khung (chấp nhận méo nếu tỉ lệ khác khung) */}
            <span className="flex size-10 overflow-hidden rounded-xl bg-[#c8102e] shadow-sm">
              <img
                src="/logo.jpeg"
                alt={t('app.logoAlt')}
                className="size-full object-fill"
              />
            </span>
            <span className="hidden text-[17px] font-semibold tracking-tight min-[420px]:inline">
              {t('app.brandPrefix')}
              <span className="text-brand">{t('app.brandSuffix')}</span>
            </span>
          </NavLink>

          <nav className="flex flex-1 items-center gap-1">
            {navItems.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end
                className={({ isActive }) =>
                  cn(
                    'text-muted-foreground hover:text-foreground rounded-md px-3 py-1.5 text-[13px] font-medium whitespace-nowrap transition-colors',
                    isActive && 'bg-accent text-foreground',
                  )
                }
              >
                {t(item.labelKey)}
              </NavLink>
            ))}
          </nav>

          <div className="flex items-center gap-1">
            <LanguageSwitcher />
            <ThemeToggle />
            <AccountMenu />
          </div>
        </div>
      </header>

      <main className="mx-auto max-w-[1440px] px-4 py-6">
        <Outlet />
      </main>
      {/* Back / Forward về đúng vị trí cuộn cũ, mở trang mới thì lên đầu trang */}
      <ScrollRestoration />
    </div>
  )
}
