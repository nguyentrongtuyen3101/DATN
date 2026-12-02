import { ArrowDownRight, ArrowUpRight, BrainCircuit, LogIn } from 'lucide-react'
import { useState, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { ErrorState } from '@/components/page-state'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { SymbolLogo, symbolDetailPath } from '@/features/symbols'
import { login } from '@/lib/auth'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { useSignals } from '../hooks'
import { formatPercent, formatPrice, VN_TIMEZONE } from '../quote'
import type { PredictionSignal, RiskLevel } from '../types'
import { fitsRiskAppetite } from '../risk'
import { TILE, TILE_GRID } from '../tile'
import { RiskBadge } from './risk-card'

const SIGNAL_LIMIT = 8
// Lấy dư rồi lọc theo khẩu vị rủi ro ở client: lọc xong vẫn còn đủ SIGNAL_LIMIT tín hiệu
const SIGNAL_FETCH = 30

type AiSignalsProps = {
  /** Người dùng có quyền xem dự đoán (đã đăng nhập, role user) */
  canView: boolean
  authLoading: boolean
  /** Khẩu vị rủi ro trong hồ sơ (null = chưa chọn -> không có bộ lọc) */
  appetite: RiskLevel | null
}

/**
 * Nội dung section "Tín hiệu AI" trang chủ: các mã có dự đoán còn hiệu lực chênh lệch mạnh nhất so với giá
 * hiện tại. Khách thấy lời mời đăng nhập; chưa có dự đoán (mô hình chưa train) thì báo đang thu thập dữ liệu.
 */
export function AiSignals({ canView, authLoading, appetite }: AiSignalsProps) {
  const { t } = useTranslation()
  const signals = useSignals(SIGNAL_FETCH, canView)
  const [fitOnly, setFitOnly] = useState(true)
  // Mã chưa đủ dữ liệu đánh giá rủi ro (riskLevel null) vẫn hiện
  const visible = (signals.data ?? [])
    .filter((s) => !appetite || !fitOnly || !s.riskLevel || fitsRiskAppetite(s.riskLevel, appetite))
    .slice(0, SIGNAL_LIMIT)

  if (authLoading || (canView && signals.isPending)) {
    return (
      <div className={cn(TILE_GRID, 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4')}>
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className="h-[210px] rounded-none border-r border-b" />
        ))}
      </div>
    )
  }
  if (!canView) {
    return (
      <Notice
        message={t('market.prediction.loginHint')}
        action={
          <Button size="sm" onClick={() => void login()}>
            <LogIn />
            {t('market.prediction.login')}
          </Button>
        }
      />
    )
  }
  if (signals.error) {
    return <ErrorState error={signals.error} title={t('market.prediction.loadFailed')} />
  }
  if (!signals.data?.length) {
    return <Notice message={t('market.signals.empty')} />
  }

  return (
    <div className="space-y-3">
      {appetite && (
        <label className="text-muted-foreground flex w-fit cursor-pointer items-center gap-2 text-xs font-medium">
          <input
            type="checkbox"
            checked={fitOnly}
            onChange={(e) => setFitOnly(e.target.checked)}
            className="accent-orange size-3.5"
          />
          {t('market.signals.fitOnly')} ({t(`market.risk.appetite_${appetite}`)})
        </label>
      )}
      <div className={cn(TILE_GRID, 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4')}>
        {visible.map((signal, i) => (
          <SignalCard key={signal.symbol.ticker} signal={signal} index={i + 1} />
        ))}
      </div>
      <p className="text-muted-foreground text-xs">{t('market.prediction.disclaimer')}</p>
    </div>
  )
}

function Notice({ message, action }: { message: string; action?: ReactNode }) {
  return (
    <Card className="flex flex-col items-start gap-3 rounded-sm px-5 sm:flex-row sm:items-center sm:justify-between">
      <p className="text-muted-foreground flex items-center gap-3">
        <BrainCircuit className="text-brand size-5 shrink-0" />
        {message}
      </p>
      {action}
    </Card>
  )
}

function SignalCard({ signal, index }: { signal: PredictionSignal; index: number }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const { symbol, prediction, expectedChangePercent: percent } = signal
  const up = percent >= 0
  const Icon = up ? ArrowUpRight : ArrowDownRight
  const targetLabel = new Intl.DateTimeFormat(intlLocale, {
    timeZone: VN_TIMEZONE,
    hour: '2-digit',
    minute: '2-digit',
    day: '2-digit',
    month: '2-digit',
  }).format(new Date(prediction.targetTime))

  // Ô kiểu editorial như thẻ giá: số thứ tự + mức rủi ro ở trên, % kỳ vọng cỡ lớn, mã in hoa ở dưới
  return (
    <Link
      to={symbolDetailPath(symbol.ticker)}
      className={cn(TILE, 'group flex min-h-[210px] flex-col')}
    >
      <div className="flex items-start justify-between gap-2">
        <span className="display text-muted-foreground group-hover:text-ink/60 text-lg leading-none">
          {String(index).padStart(2, '0')}.
        </span>
        {signal.riskLevel && <RiskBadge level={signal.riskLevel} />}
      </div>

      <p
        className={cn(
          'display group-hover:text-ink mt-4 flex items-center text-5xl',
          up ? 'text-up' : 'text-down',
        )}
      >
        <Icon className="mr-0.5 size-9" strokeWidth={2.5} />
        {formatPercent(percent, intlLocale)}
      </p>
      <p className="text-muted-foreground group-hover:text-ink/70 mt-1 text-xs">
        {t('market.prediction.priceAt', { time: targetLabel })}:{' '}
        <span className="text-foreground group-hover:text-ink font-medium tabular-nums">
          {formatPrice(prediction.predictedPrice, symbol.assetType, intlLocale)}
        </span>
      </p>

      <div className="group-hover:border-ink/20 mt-auto flex items-center gap-2 border-t pt-2">
        <SymbolLogo
          ticker={symbol.ticker}
          assetType={symbol.assetType}
          exchange={symbol.exchange}
          size="sm"
        />
        <span className="display min-w-0 truncate text-base leading-none">{symbol.ticker}</span>
        {prediction.confidence != null && (
          <span className="text-muted-foreground group-hover:text-ink/70 ml-auto shrink-0 text-[11px] tabular-nums">
            {t('market.prediction.accuracy')}{' '}
            {new Intl.NumberFormat(intlLocale, {
              style: 'percent',
              maximumFractionDigits: 0,
            }).format(prediction.confidence)}
          </span>
        )}
      </div>
    </Link>
  )
}
