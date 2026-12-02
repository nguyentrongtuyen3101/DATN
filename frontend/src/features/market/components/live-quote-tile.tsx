import { Link } from 'react-router'

import { Skeleton } from '@/components/ui/skeleton'
import { symbolDetailPath, type AssetType } from '@/features/symbols'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { useCandles, useLatestPrice } from '../hooks'
import { computeChange, formatPercent, formatPrice } from '../quote'

type LiveQuoteTileProps = {
  ticker: string
  /** Tên ngắn hiện thay cho mã (vd "Bitcoin"), bỏ trống thì hiện mã */
  label?: string
  assetType: AssetType
  className?: string
}

/**
 * Ô giá trực tiếp trên nền đen của khối mở đầu trang chủ: giá cỡ lớn + % so với phiên trước, cập nhật realtime.
 * Màu chữ cố định (không theo chế độ sáng / tối) vì nền luôn đen.
 */
export function LiveQuoteTile({ ticker, label, assetType, className }: LiveQuoteTileProps) {
  const { intlLocale } = useLanguage()
  const price = useLatestPrice(ticker)
  const daily = useCandles(ticker, '1d', 2)

  const quote = price.data
  const change = quote && daily.data ? computeChange(quote.price, daily.data) : null
  const up = change ? change.percent >= 0 : null

  return (
    <Link
      to={symbolDetailPath(ticker)}
      className={cn('group block px-6 py-5 transition-colors hover:bg-white/5 sm:px-8', className)}
    >
      <p className="flex flex-wrap items-center justify-between gap-x-2 text-[11px] font-semibold tracking-[0.14em] text-[#8f8a83] uppercase">
        <span className="whitespace-nowrap">{label ?? ticker}</span>
        {change && (
          <span className={cn('tabular-nums', up ? 'text-[#16c784]' : 'text-[#f6465d]')}>
            {formatPercent(change.percent, intlLocale)}
          </span>
        )}
      </p>
      {price.isPending ? (
        <Skeleton className="mt-2 h-10 w-36 bg-white/10" />
      ) : (
        <p className="display group-hover:text-orange mt-1 text-3xl text-[#f2efe9] transition-colors sm:text-[2.6rem]">
          {quote ? formatPrice(quote.price, assetType, intlLocale) : '—'}
        </p>
      )}
    </Link>
  )
}
