import { Activity, BarChart3, TrendingDown, TrendingUp } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { ErrorState } from '@/components/page-state'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { SymbolLogo, symbolDetailPath } from '@/features/symbols'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { useAnomalies } from '../hooks'
import { formatPrice, formatTime } from '../quote'
import type { Anomaly } from '../types'

const ANOMALY_LIMIT = 8

/**
 * Nội dung section "Biến động bất thường" trang chủ: mã có khối lượng / giá nến 5 phút vừa đóng khác hẳn
 * thường ngày của chính nó. Công khai (chỉ dùng dữ liệu giá), tự làm mới mỗi phút.
 */
export function Anomalies() {
  const { t } = useTranslation()
  const anomalies = useAnomalies(ANOMALY_LIMIT)

  if (anomalies.isPending) {
    return <Skeleton className="h-40 rounded-sm" />
  }
  if (anomalies.error) {
    return <ErrorState error={anomalies.error} />
  }
  if (!anomalies.data.length) {
    return (
      <Card className="flex flex-row items-center gap-3 rounded-sm px-5">
        <Activity className="text-brand size-5 shrink-0" />
        <p className="text-muted-foreground">{t('market.anomalies.empty')}</p>
      </Card>
    )
  }
  return (
    <Card className="gap-0 rounded-sm py-0">
      <ul className="divide-y">
        {anomalies.data.map((a) => (
          <AnomalyRow key={`${a.symbol.ticker}-${a.openTime}`} anomaly={a} />
        ))}
      </ul>
    </Card>
  )
}

function AnomalyRow({ anomaly: a }: { anomaly: Anomaly }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const number = (value: number, digits = 1) =>
    new Intl.NumberFormat(intlLocale, { maximumFractionDigits: digits }).format(value)
  const up = (a.returnPct ?? 0) >= 0

  return (
    <li>
      <Link
        to={symbolDetailPath(a.symbol.ticker)}
        className="hover:bg-accent/50 flex flex-wrap items-center gap-x-4 gap-y-2 px-5 py-3 transition-colors"
      >
        <span className="flex min-w-[9rem] items-center gap-2.5">
          <SymbolLogo
            ticker={a.symbol.ticker}
            assetType={a.symbol.assetType}
            exchange={a.symbol.exchange}
          />
          <span className="display text-lg">{a.symbol.ticker}</span>
        </span>
        <span className="flex flex-1 flex-wrap gap-2">
          {a.kinds.includes('volume_spike') && a.volumeRatio != null && (
            <Tag icon={<BarChart3 className="size-3.5" />} className="bg-orange/15 text-brand">
              {t('market.anomalies.volume_spike', { ratio: number(a.volumeRatio) })}
            </Tag>
          )}
          {a.kinds.includes('price_move') && a.returnPct != null && (
            <Tag
              icon={
                up ? <TrendingUp className="size-3.5" /> : <TrendingDown className="size-3.5" />
              }
              className={up ? 'bg-up/15 text-up' : 'bg-down/15 text-down'}
            >
              {t('market.anomalies.price_move', {
                dir: t(up ? 'market.reasons.up' : 'market.reasons.down'),
                pct: `${number(Math.abs(a.returnPct), 2)}%`,
              })}
            </Tag>
          )}
        </span>
        <span className="text-muted-foreground text-xs tabular-nums">
          {formatPrice(a.close, a.symbol.assetType, intlLocale)} ·{' '}
          {t('market.anomalies.at', { time: formatTime(a.openTime, intlLocale) })}
        </span>
      </Link>
    </li>
  )
}

function Tag({
  icon,
  className,
  children,
}: {
  icon: React.ReactNode
  className: string
  children: React.ReactNode
}) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1.5 rounded-sm px-2 py-0.5 text-xs font-semibold',
        className,
      )}
    >
      {icon}
      {children}
    </span>
  )
}
