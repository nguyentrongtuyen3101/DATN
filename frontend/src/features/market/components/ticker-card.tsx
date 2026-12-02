import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Skeleton } from '@/components/ui/skeleton'
import { SymbolLogo, symbolDetailPath, type AssetType } from '@/features/symbols'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { useCandles, useLatestPrice } from '../hooks'
import { computeChange, formatPercent, formatPrice, formatTime } from '../quote'
import { TILE } from '../tile'
import { Sparkline } from './sparkline'

// Biểu đồ mini: 60 nến 5 phút gần nhất (~ 1 phiên giao dịch cổ phiếu / 5 giờ crypto)
const SPARKLINE_TIMEFRAME = '5m'
const SPARKLINE_POINTS = 60
const EMPTY = '—'
const BLANK = ' ' // giữ chỗ dòng trống để thẻ không nhảy chiều cao

type Trend = 'up' | 'down' | 'flat'

const TREND_TEXT: Record<Trend, string> = {
  up: 'text-up',
  down: 'text-down',
  flat: 'text-muted-foreground',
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
  /** Số thứ tự hiện ở góc ô ("01") - thứ hạng trong danh sách top; bỏ trống thì không hiện */
  index?: number
}

/**
 * Ô giá kiểu editorial: ô liền nhau trong lưới chung đường kẻ (TILE_GRID), số thứ tự + % thay đổi ở trên,
 * biểu đồ mini dạng đường, giá cỡ lớn + mã in hoa ở dưới. Rê chuột: cả ô chuyển nền cam, chữ đen.
 */
export function TickerCard({ ticker, name, assetType, exchange, index }: TickerCardProps) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const price = useLatestPrice(ticker)
  const daily = useCandles(ticker, '1d', 2)
  const intraday = useCandles(ticker, SPARKLINE_TIMEFRAME, SPARKLINE_POINTS)

  const quote = price.data
  const change = quote && daily.data ? computeChange(quote.price, daily.data) : null
  const trend: Trend = !change || change.percent === 0 ? 'flat' : change.percent > 0 ? 'up' : 'down'
  const flash = usePriceFlash(quote?.price)

  return (
    <Link to={symbolDetailPath(ticker)} className={cn(TILE, 'group flex min-h-[196px] flex-col')}>
      <div className="flex items-start justify-between gap-2">
        <span className="display text-muted-foreground group-hover:text-ink/60 text-lg leading-none">
          {index !== undefined ? `${String(index).padStart(2, '0')}.` : BLANK}
        </span>
        <span
          className={cn(
            'group-hover:text-ink text-xs font-semibold tracking-[0.06em] tabular-nums',
            TREND_TEXT[trend],
          )}
        >
          {change
            ? `${trend === 'up' ? '▲' : trend === 'down' ? '▼' : '■'} ${formatPercent(change.percent, intlLocale)}`
            : EMPTY}
        </span>
      </div>

      {/* Biểu đồ mini: đường mảnh, màu theo xu hướng; ô chuyển cam thì đường chuyển đen */}
      <Sparkline
        values={(intraday.data ?? []).map((c) => c.close)}
        trend={trend}
        lineOnly
        className={cn('group-hover:text-ink mt-3 h-12', TREND_TEXT[trend])}
      />

      <div className="mt-auto pt-3">
        {price.isPending ? (
          <Skeleton className="h-9 w-32" />
        ) : (
          <p
            key={flash.count}
            className={cn(
              'display -mx-1 w-fit rounded-sm px-1 text-[2rem] leading-tight',
              !quote && 'text-muted-foreground',
              flash.dir === 'up' && 'animate-flash-up',
              flash.dir === 'down' && 'animate-flash-down',
            )}
          >
            {quote ? formatPrice(quote.price, assetType, intlLocale) : EMPTY}
          </p>
        )}
        <div className="group-hover:border-ink/20 mt-2 flex min-w-0 items-center gap-2 border-t pt-2">
          <SymbolLogo ticker={ticker} assetType={assetType} exchange={exchange} size="sm" />
          <span className="display shrink-0 text-base leading-none">{ticker}</span>
          <span className="text-muted-foreground group-hover:text-ink/70 min-w-0 truncate text-xs">
            {name !== ticker ? name : BLANK}
          </span>
        </div>
        <p className="text-muted-foreground group-hover:text-ink/70 mt-1 text-[11px]">
          {price.error
            ? t('market.card.loadFailed')
            : quote
              ? t('market.card.updatedAt', { time: formatTime(quote.recordedAt, intlLocale) })
              : price.isPending
                ? BLANK
                : t('market.card.noData')}
        </p>
      </div>
    </Link>
  )
}
