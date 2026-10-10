import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Card } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { SymbolLogo, symbolDetailPath, type AssetType } from '@/features/symbols'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { useCandles, useLatestPrice } from '../hooks'
import { computeChange, formatPrice, formatTime } from '../quote'
import { PriceChange } from './price-change'
import { Sparkline } from './sparkline'

// Biểu đồ mini: 60 nến 5 phút gần nhất (~ 1 phiên giao dịch cổ phiếu / 5 giờ crypto)
const SPARKLINE_TIMEFRAME = '5m'
const SPARKLINE_POINTS = 60
const EMPTY = '—'
const BLANK = '\u00a0' // giữ chỗ dòng trống để thẻ không nhảy chiều cao

type TickerCardProps = {
  ticker: string
  name: string
  assetType: AssetType
  exchange: string
}

export function TickerCard({ ticker, name, assetType, exchange }: TickerCardProps) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const price = useLatestPrice(ticker)
  const daily = useCandles(ticker, '1d', 2)
  const intraday = useCandles(ticker, SPARKLINE_TIMEFRAME, SPARKLINE_POINTS)

  const quote = price.data
  const change = quote && daily.data ? computeChange(quote.price, daily.data) : null
  const trend = !change || change.percent === 0 ? 'flat' : change.percent > 0 ? 'up' : 'down'

  return (
    <Link to={symbolDetailPath(ticker)} className="rounded-xl">
      <Card size="sm" className="hover:border-input gap-3 transition-colors">
        <div className="flex items-start justify-between gap-2 px-(--card-spacing)">
          <div className="flex min-w-0 items-center gap-2.5">
            <SymbolLogo ticker={ticker} assetType={assetType} exchange={exchange} />
            <div className="min-w-0">
              <p className="font-semibold">{ticker}</p>
              <p className="text-muted-foreground truncate text-xs">
                {name !== ticker ? name : BLANK}
              </p>
            </div>
          </div>
          {quote && <PriceChange change={change} />}
        </div>

        <div className="px-(--card-spacing)">
          {price.isPending ? (
            <Skeleton className="h-7 w-32" />
          ) : (
            <p
              className={cn(
                'text-xl font-semibold tracking-tight tabular-nums sm:text-2xl',
                !quote && 'text-muted-foreground',
              )}
            >
              {quote ? formatPrice(quote.price, assetType, intlLocale) : EMPTY}
            </p>
          )}
        </div>

        <Sparkline values={(intraday.data ?? []).map((c) => c.close)} trend={trend} />

        <p className="text-muted-foreground px-(--card-spacing) text-xs">
          {price.error
            ? t('market.card.loadFailed')
            : quote
              ? t('market.card.updatedAt', { time: formatTime(quote.recordedAt, intlLocale) })
              : price.isPending
                ? BLANK
                : t('market.card.noData')}
        </p>
      </Card>
    </Link>
  )
}
