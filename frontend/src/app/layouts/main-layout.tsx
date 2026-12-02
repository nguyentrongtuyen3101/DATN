import { useTranslation } from 'react-i18next'
import { NavLink, Outlet, ScrollRestoration } from 'react-router'

import { AccountMenu, useCurrentUser } from '@/features/auth'
import { LanguageSwitcher, ThemeToggle } from '@/features/preferences'
import { cn } from '@/lib/utils'

const navItems = [
  { to: '/', labelKey: 'app.nav.market', adminOnly: false },
  { to: '/admin', labelKey: 'app.nav.admin', adminOnly: true },
] as const

export function MainLayout() {
  const { t } = useTranslation()
  const { roles } = useCurrentUser()
  // Link quản trị chỉ hiện với admin (route /admin vẫn tự kiểm tra quyền)
  const visibleNav = navItems.filter((item) => !item.adminOnly || roles.includes('admin'))

  return (
    <div className="bg-background min-h-svh">
      <header className="bg-background/85 sticky top-0 z-20 border-b backdrop-blur-md">
        <div className="mx-auto flex h-16 max-w-[1440px] items-center gap-3 px-4 sm:gap-6">
          <NavLink to="/" className="flex shrink-0 items-center gap-3">
            {/* object-fill: kéo giãn ảnh vừa đúng khung (chấp nhận méo nếu tỉ lệ khác khung) */}
            <span className="flex size-10 overflow-hidden rounded-sm bg-[#c8102e]">
              <img src="/logo.jpeg" alt={t('app.logoAlt')} className="size-full object-fill" />
            </span>
            <span className="display hidden text-2xl sm:inline">
              {t('app.brandPrefix')}
              <span className="text-brand">{t('app.brandSuffix')}</span>
            </span>
          </NavLink>

          <nav className="flex flex-1 items-center gap-1">
            {visibleNav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end
                className={({ isActive }) =>
                  cn(
                    'text-muted-foreground hover:text-foreground rounded-sm px-3 py-1.5 text-[12px] font-semibold tracking-[0.12em] whitespace-nowrap uppercase transition-colors',
                    isActive && 'bg-orange text-ink hover:text-ink',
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

      <main className="mx-auto max-w-[1440px] px-4 py-8">
        <Outlet />
      </main>
      {/* Back / Forward về đúng vị trí cuộn cũ, mở trang mới thì lên đầu trang */}
      <ScrollRestoration />
    </div>
  )
}
