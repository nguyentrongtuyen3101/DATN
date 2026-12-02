import { ShieldAlert, ShieldCheck, Gauge } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/page-state'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { useRisk } from '../hooks'
import { fitsRiskAppetite } from '../risk'
import type { RiskLevel } from '../types'

const LEVEL_STYLE: Record<RiskLevel, string> = {
  low: 'bg-up/15 text-up',
  medium: 'bg-orange/15 text-brand',
  high: 'bg-down/15 text-down',
}

export function RiskBadge({ level, className }: { level: RiskLevel; className?: string }) {
  const { t } = useTranslation()
  return (
    <span
      className={cn(
        'inline-flex h-5 items-center rounded-sm px-1.5 text-[10px] font-semibold tracking-[0.08em] uppercase',
        LEVEL_STYLE[level],
        className,
      )}
    >
      {t(`market.risk.level_${level}`)}
    </span>
  )
}

type RiskCardProps = {
  ticker: string
  /** Khẩu vị rủi ro trong hồ sơ người dùng (null = chưa đăng nhập / chưa chọn) */
  appetite: RiskLevel | null
  showHelp?: boolean
}

/** Hồ sơ rủi ro của mã: biến động năm hoá, sụt giảm lớn nhất, beta / tương quan với thị trường. */
export function RiskCard({ ticker, appetite, showHelp = false }: RiskCardProps) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const risk = useRisk(ticker)
  const r = risk.data

  const percent = (value: number) =>
    new Intl.NumberFormat(intlLocale, { style: 'percent', maximumFractionDigits: 1 }).format(value)
  const number = (value: number) =>
    new Intl.NumberFormat(intlLocale, { maximumFractionDigits: 2 }).format(value)

  const fits = r?.level && appetite ? fitsRiskAppetite(r.level, appetite) : null
  const stats = r
    ? [
        {
          label: t('market.risk.volatility'),
          value: r.volatility != null ? percent(r.volatility) : '—',
        },
        {
          label: t('market.risk.maxDrawdown'),
          value: r.maxDrawdown != null ? percent(r.maxDrawdown) : '—',
        },
        {
          label: t('market.risk.beta', { benchmark: r.benchmark }),
          value: r.beta != null ? number(r.beta) : '—',
        },
        {
          label: t('market.risk.correlation', { benchmark: r.benchmark }),
          value: r.correlation != null ? number(r.correlation) : '—',
        },
      ]
    : []

  return (
    <Card>
      <CardHeader className="flex flex-row items-center justify-between gap-3">
        <CardTitle className="flex items-center gap-2">
          <Gauge className="text-brand size-4" />
          {t('market.risk.title')}
        </CardTitle>
        {r?.level && <RiskBadge level={r.level} />}
      </CardHeader>
      <CardContent className="space-y-4">
        {risk.isPending ? (
          <Skeleton className="h-16 w-full" />
        ) : risk.error ? (
          <ErrorState error={risk.error} />
        ) : !r || !r.level ? (
          <p className="text-muted-foreground">
            {t('market.risk.notEnough', { samples: r?.samples ?? 0 })}
          </p>
        ) : (
          <>
            <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
              {stats.map((s) => (
                <div key={s.label}>
                  <dt className="text-muted-foreground text-[11px] font-semibold tracking-[0.12em] uppercase">
                    {s.label}
                  </dt>
                  <dd className="display mt-1 text-2xl">{s.value}</dd>
                </div>
              ))}
            </dl>
            {fits != null && appetite && (
              <p
                className={cn(
                  'flex items-center gap-2 rounded-sm p-3 text-sm font-medium',
                  fits ? 'bg-up/10 text-up' : 'bg-down/10 text-down',
                )}
              >
                {fits ? <ShieldCheck className="size-4" /> : <ShieldAlert className="size-4" />}
                {t(fits ? 'market.risk.fit' : 'market.risk.misfit', {
                  appetite: t(`market.risk.appetite_${appetite}`),
                })}
              </p>
            )}
            <p className="text-muted-foreground text-xs">
              {t('market.risk.hint')}
              {showHelp && <span className="mt-1 block">{t('market.risk.help')}</span>}
            </p>
          </>
        )}
      </CardContent>
    </Card>
  )
}
