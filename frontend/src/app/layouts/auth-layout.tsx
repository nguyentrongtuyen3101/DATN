import { ArrowLeft } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link, Outlet } from 'react-router'

import { LanguageSwitcher, ThemeToggle } from '@/features/preferences'

const FEATURE_KEYS = ['realtime', 'forecast', 'anomaly', 'risk'] as const

/**
 * Khung trang đăng nhập / đăng ký / quên mật khẩu: chia đôi màn hình.
 * Trái (từ lg): khối đen cố định ở cả 2 chế độ sáng / tối - lưới mờ, đường giá cam đi lên, khẩu hiệu cỡ lớn
 * + 4 ô tính năng. Phải: form (Outlet) trên nền trang. Màn hẹp chỉ còn form.
 */
export function AuthLayout() {
  const { t } = useTranslation()

  return (
    <div className="bg-background flex min-h-svh flex-col">
      <header className="bg-background relative z-10 border-b">
        <div className="mx-auto flex h-16 max-w-[1440px] items-center justify-between gap-3 px-4 sm:px-8">
          <Link to="/" className="flex items-center gap-3">
            <span className="flex size-10 overflow-hidden rounded-sm bg-[#c8102e]">
              <img src="/logo.jpeg" alt={t('app.logoAlt')} className="size-full object-fill" />
            </span>
            <span className="display text-2xl">
              {t('app.brandPrefix')}
              <span className="text-brand">{t('app.brandSuffix')}</span>
            </span>
          </Link>
          <div className="flex items-center gap-1">
            <LanguageSwitcher />
            <ThemeToggle />
          </div>
        </div>
      </header>

      <div className="grid flex-1 lg:grid-cols-2">
        <aside className="bg-ink relative hidden overflow-hidden text-white lg:flex lg:flex-col">
          <Backdrop />
          {/* Biểu đồ chiếm phần trống phía trên chữ, tự co theo chiều cao màn hình -> không bao giờ đè lên chữ */}
          <div className="relative min-h-32 flex-1">
            <div className="absolute inset-x-10 top-10 bottom-2 xl:inset-x-16">
              <PriceChart />
            </div>
          </div>
          <div className="relative px-10 pb-10 xl:px-16 xl:pb-14">
            <p className="eyebrow text-orange">{t('auth.hero.eyebrow')}</p>
            <h2 className="display mt-4 text-[3.25rem] leading-[1.1] uppercase xl:text-[4rem]">
              <span className="text-white/45">{t('auth.hero.line1')}</span>
              <br />
              {t('auth.hero.line2')}
            </h2>
            <ul className="mt-10 grid grid-cols-2 border-t border-l border-white/15">
              {FEATURE_KEYS.map((key, i) => (
                <li key={key} className="border-r border-b border-white/15 px-5 py-4">
                  <p className="text-orange text-xs font-bold">{String(i + 1).padStart(2, '0')}</p>
                  <p className="mt-1.5 text-[13px] font-bold tracking-[0.08em] uppercase">
                    {t(`auth.hero.features.${key}`)}
                  </p>
                </li>
              ))}
            </ul>
          </div>
        </aside>

        <main className="flex flex-col px-4 py-10 sm:px-8">
          <div className="mx-auto flex w-full max-w-[460px] flex-1 flex-col justify-center">
            <Outlet />
          </div>
          <Link
            to="/"
            className="text-muted-foreground hover:text-foreground mx-auto mt-10 inline-flex items-center gap-1.5 text-xs"
          >
            <ArrowLeft className="size-3.5" />
            {t('auth.backToMarket')}
          </Link>
        </main>
      </div>
    </div>
  )
}

/** Nền khối trái (trang trí): quầng cam góc trên phải, lưới mờ, 2 dải cong mờ, tối dần về phía dưới. */
function Backdrop() {
  return (
    <svg
      aria-hidden
      className="absolute inset-0 size-full"
      viewBox="0 0 600 800"
      preserveAspectRatio="xMidYMid slice"
    >
      <defs>
        <pattern id="auth-grid" width="40" height="40" patternUnits="userSpaceOnUse">
          <path d="M40 0H0V40" fill="none" stroke="white" strokeOpacity="0.05" />
        </pattern>
        <radialGradient id="auth-glow" cx="0.82" cy="0.12" r="0.75">
          <stop offset="0" stopColor="#ff5a1f" stopOpacity="0.35" />
          <stop offset="0.55" stopColor="#ff5a1f" stopOpacity="0.06" />
          <stop offset="1" stopColor="#ff5a1f" stopOpacity="0" />
        </radialGradient>
        <linearGradient id="auth-fade" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0.5" stopColor="#0d0d0d" stopOpacity="0" />
          <stop offset="0.95" stopColor="#0d0d0d" stopOpacity="0.9" />
        </linearGradient>
      </defs>
      <rect width="600" height="800" fill="url(#auth-glow)" />
      <rect width="600" height="800" fill="url(#auth-grid)" />
      <path
        d="M-40 640C120 560 260 640 380 520S560 330 660 380"
        fill="none"
        stroke="white"
        strokeOpacity="0.05"
        strokeWidth="26"
      />
      <path
        d="M150 -20C120 180 200 320 160 520S60 760 90 840"
        fill="none"
        stroke="white"
        strokeOpacity="0.04"
        strokeWidth="18"
      />
      <rect width="600" height="800" fill="url(#auth-fade)" />
    </svg>
  )
}

// Nến mờ phía sau đường giá: [x, thân trên, thân dưới, râu trên, râu dưới, tăng?]
const CANDLES: [number, number, number, number, number, boolean][] = [
  [70, 520, 580, 500, 600, false],
  [110, 500, 545, 480, 565, true],
  [150, 470, 520, 450, 540, true],
  [190, 480, 530, 465, 550, false],
  [230, 430, 490, 410, 505, true],
  [270, 420, 455, 400, 470, true],
  [310, 435, 470, 420, 490, false],
  [350, 380, 440, 360, 455, true],
  [390, 350, 395, 330, 410, true],
  [430, 365, 400, 345, 420, false],
  [470, 300, 360, 280, 375, true],
  [510, 260, 315, 240, 330, true],
]

/** Đường giá cam đi lên từ chấm rỗng (điểm bắt đầu) tới chấm cam có quầng sáng (giá hiện tại). */
function PriceChart() {
  return (
    <svg
      aria-hidden
      className="size-full"
      viewBox="30 160 560 470"
      preserveAspectRatio="xMidYMid meet"
    >
      {CANDLES.map(([x, top, bottom, high, low, up]) => (
        <g key={x} opacity="0.16" stroke={up ? '#ff5a1f' : 'white'} fill={up ? '#ff5a1f' : 'none'}>
          <line x1={x} x2={x} y1={high} y2={low} strokeWidth="1.5" />
          <rect x={x - 7} y={top} width="14" height={bottom - top} rx="1" strokeWidth="1.5" />
        </g>
      ))}
      <path
        d="M60 560C100 548 120 500 160 505S215 470 250 452 300 470 330 440 370 380 410 372 450 340 480 318 520 250 545 210"
        fill="none"
        stroke="#ff5a1f"
        strokeWidth="5"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <circle cx="60" cy="560" r="11" fill="#0d0d0d" stroke="white" strokeWidth="5" />
      <circle cx="545" cy="210" r="32" fill="#ff5a1f" opacity="0.22" />
      <circle cx="545" cy="210" r="15" fill="#ff5a1f" />
    </svg>
  )
}
