import { useState } from 'react'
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
const BLANK = ' ' // giữ chỗ dòng trống để thẻ không nhảy chiều cao

type Trend = 'up' | 'down' | 'flat'

// Màu theo xu hướng trong phiên: viền khi rê chuột + quầng sáng góc thẻ
const TREND_STYLES: Record<Trend, { border: string; glow: string }> = {
  up: { border: 'group-hover:border-up/50', glow: 'bg-up' },
  down: { border: 'group-hover:border-down/50', glow: 'bg-down' },
  flat: { border: 'group-hover:border-input', glow: 'bg-muted-foreground' },
}

/**
 * Hướng thay đổi của lần đổi giá gần nhất, kèm bộ đếm để làm key: đổi key thì phần tử được tạo lại và
 * hiệu ứng nháy chạy lại từ đầu. Lần hiện giá đầu tiên không nháy.
 */
function usePriceFlash(price: number | undefined) {
  const [state, setState] = useState({ price, dir: null as 'up' | 'down' | null, count: 0 })
  if (price !== state.price) {
    const dir =
      price === undefined || state.price === undefined || price === state.price
        ? null
        : price > state.price
          ? 'up'
          : 'down'
    setState({ price, dir, count: state.count + 1 })
  }
  return state
}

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
  const trend: Trend = !change || change.percent === 0 ? 'flat' : change.percent > 0 ? 'up' : 'down'
  const flash = usePriceFlash(quote?.price)
  const styles = TREND_STYLES[trend]

  return (
    <Link to={symbolDetailPath(ticker)} className="group block rounded-xl">
      <Card
        size="sm"
        className={cn(
          'relative h-full gap-2.5 pb-0 transition-[translate,box-shadow,border-color] duration-200',
          'group-hover:-translate-y-0.5 group-hover:shadow-lg group-hover:shadow-black/10 motion-reduce:transform-none',
          styles.border,
        )}
      >
        <div
          aria-hidden="true"
          className={cn(
            'pointer-events-none absolute -top-12 -right-12 size-32 rounded-full opacity-[0.12] blur-3xl transition-opacity duration-300 group-hover:opacity-25',
            styles.glow,
          )}
        />

        <div className="relative flex items-start justify-between gap-2 px-(--card-spacing)">
          <div className="flex min-w-0 items-center gap-2.5">
            <SymbolLogo ticker={ticker} assetType={assetType} exchange={exchange} />
            <div className="min-w-0">
              <p className="truncate leading-tight font-semibold">{ticker}</p>
              <p className="text-muted-foreground truncate text-xs">
                {name !== ticker ? name : BLANK}
              </p>
            </div>
          </div>
          {quote && <PriceChange change={change} />}
        </div>

        <div className="relative px-(--card-spacing) pt-1">
          {price.isPending ? (
            <Skeleton className="h-8 w-32" />
          ) : (
            <p
              key={flash.count}
              className={cn(
                '-mx-1 w-fit rounded-md px-1 text-xl font-semibold tracking-tight tabular-nums xl:text-2xl',
                !quote && 'text-muted-foreground',
                flash.dir === 'up' && 'animate-flash-up',
                flash.dir === 'down' && 'animate-flash-down',
              )}
            >
              {quote ? formatPrice(quote.price, assetType, intlLocale) : EMPTY}
            </p>
          )}
          <p className="text-muted-foreground mt-1 text-xs">
            {price.error
              ? t('market.card.loadFailed')
              : quote
                ? t('market.card.updatedAt', { time: formatTime(quote.recordedAt, intlLocale) })
                : price.isPending
                  ? BLANK
                  : t('market.card.noData')}
          </p>
        </div>

        {/* Biểu đồ mini tràn sát đáy thẻ */}
        <Sparkline
          values={(intraday.data ?? []).map((c) => c.close)}
          trend={trend}
          className="mt-auto h-14"
        />
      </Card>
    </Link>
  )
}
