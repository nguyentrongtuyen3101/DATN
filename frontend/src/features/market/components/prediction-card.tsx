import { ArrowDownRight, ArrowUpRight, BrainCircuit, LogIn, Minus } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { ErrorState } from '@/components/page-state'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import type { AssetType } from '@/features/symbols'
import { login } from '@/lib/auth'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { useLatestPrice, usePredictions } from '../hooks'
import { formatPercent, formatPrice, VN_TIMEZONE } from '../quote'

type PredictionCardProps = {
  ticker: string
  assetType: AssetType
  /** Người dùng có quyền xem dự đoán (đã đăng nhập, role user) */
  canView: boolean
  authLoading: boolean
  /** Người mới bắt đầu (hồ sơ): hiện giải thích dự đoán AI */
  showHelp?: boolean
}

/**
 * Dự đoán giá mới nhất của ML service: giá dự đoán tại thời điểm tới, % so với giá hiện tại và độ chính xác
 * hướng của mô hình (tỉ lệ đoán đúng chiều khi kiểm tra walk-forward).
 */
export function PredictionCard({
  ticker,
  assetType,
  canView,
  authLoading,
  showHelp = false,
}: PredictionCardProps) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const predictions = usePredictions(ticker, canView)
  const price = useLatestPrice(ticker)

  // Mỗi lượt dự đoán nhắm tới thời điểm xa hơn lượt trước -> phần tử cuối là lượt mới nhất
  const latest = predictions.data?.at(-1)
  const current = price.data?.price
  const percent = latest && current ? (latest.predictedPrice / current - 1) * 100 : null
  const direction = percent == null || percent === 0 ? 'flat' : percent > 0 ? 'up' : 'down'
  const Icon = direction === 'up' ? ArrowUpRight : direction === 'down' ? ArrowDownRight : Minus
  const targetLabel = latest
    ? new Intl.DateTimeFormat(intlLocale, {
        timeZone: VN_TIMEZONE,
        hour: '2-digit',
        minute: '2-digit',
        day: '2-digit',
        month: '2-digit',
      }).format(new Date(latest.targetTime))
    : ''

  return (
    <Card>
      <CardHeader className="flex flex-row items-center justify-between gap-3">
        <CardTitle className="flex items-center gap-2">
          <BrainCircuit className="text-brand size-4" />
          {t('market.prediction.title')}
        </CardTitle>
        {latest && <Badge variant="outline">{latest.modelName}</Badge>}
      </CardHeader>
      <CardContent>
        {authLoading ? (
          <Skeleton className="h-16 w-full" />
        ) : !canView ? (
          <div className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
            <p className="text-muted-foreground">{t('market.prediction.loginHint')}</p>
            <Button size="sm" variant="outline" onClick={() => void login()}>
              <LogIn />
              {t('market.prediction.login')}
            </Button>
          </div>
        ) : predictions.isPending ? (
          <Skeleton className="h-16 w-full" />
        ) : predictions.error ? (
          <ErrorState error={predictions.error} title={t('market.prediction.loadFailed')} />
        ) : !latest ? (
          <p className="text-muted-foreground">{t('market.prediction.empty')}</p>
        ) : (
          <div className="space-y-4">
            <div className="flex flex-wrap items-end gap-x-8 gap-y-3">
              <div>
                <p className="text-muted-foreground text-xs">
                  {t('market.prediction.priceAt', { time: targetLabel })}
                </p>
                <p className="text-2xl font-semibold tracking-tight tabular-nums">
                  {formatPrice(latest.predictedPrice, assetType, intlLocale)}
                </p>
              </div>
              {percent != null && (
                <div
                  className={cn(
                    'flex items-center gap-1 pb-1 text-lg font-semibold tabular-nums',
                    direction === 'up' && 'text-up',
                    direction === 'down' && 'text-down',
                    direction === 'flat' && 'text-muted-foreground',
                  )}
                >
                  <Icon className="size-5" />
                  {formatPercent(percent, intlLocale)}
                  <span className="text-muted-foreground ml-1 text-xs font-normal">
                    {t('market.prediction.vsCurrent')}
                  </span>
                </div>
              )}
              {latest.confidence != null && (
                <div>
                  <p className="text-muted-foreground text-xs">{t('market.prediction.accuracy')}</p>
                  <p className="text-lg font-semibold tabular-nums">
                    {new Intl.NumberFormat(intlLocale, {
                      style: 'percent',
                      maximumFractionDigits: 1,
                    }).format(latest.confidence)}
                  </p>
                </div>
              )}
            </div>
            {showHelp && (
              <p className="bg-muted/50 text-muted-foreground rounded-lg p-3 text-xs">
                {t('market.prediction.help')}
              </p>
            )}
            <p className="text-muted-foreground text-xs">{t('market.prediction.disclaimer')}</p>
          </div>
        )}
      </CardContent>
    </Card>
  )
}
