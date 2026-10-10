import { ChartLine } from 'lucide-react'
import { useState } from 'react'

import { cn } from '@/lib/utils'

import { baseAsset, symbolLogoUrl } from '../logo'
import type { AssetType } from '../types'

const SIZES = {
  sm: 'size-6 text-[9px]',
  md: 'size-8 text-[10px]',
  lg: 'size-11 text-xs',
} as const

type SymbolLogoProps = {
  ticker: string
  assetType: AssetType
  /** Sàn của mã - dùng để chọn logo cho chỉ số (logo sở giao dịch) */
  exchange?: string
  size?: keyof typeof SIZES
  className?: string
}

/**
 * Logo của mã. Logo chỉ để nhận diện nhanh - mã luôn được ghi bằng chữ ngay cạnh, nên ảnh là trang trí
 * (alt rỗng). Không có logo / tải lỗi -> chữ cái đầu của mã, chỉ số không rõ sàn -> icon biểu đồ.
 */
export function SymbolLogo({
  ticker,
  assetType,
  exchange,
  size = 'md',
  className,
}: SymbolLogoProps) {
  const src = symbolLogoUrl(ticker, assetType, exchange)
  // Nhớ URL đã lỗi thay vì cờ true/false -> đổi sang mã khác (src khác) thì tự thử tải lại
  const [failedSrc, setFailedSrc] = useState<string | null>(null)
  const showImage = src !== null && failedSrc !== src

  return (
    <span
      aria-hidden="true"
      className={cn(
        'inline-flex shrink-0 items-center justify-center overflow-hidden rounded-md border font-semibold',
        // Logo doanh nghiệp thường vẽ cho nền trắng -> giữ nền trắng cả ở giao diện tối
        showImage ? 'bg-white' : 'bg-secondary text-muted-foreground',
        SIZES[size],
        className,
      )}
    >
      {showImage ? (
        <img
          src={src}
          alt=""
          loading="lazy"
          decoding="async"
          referrerPolicy="no-referrer"
          className="size-full object-contain p-0.5"
          onError={() => setFailedSrc(src)}
        />
      ) : assetType === 'index' ? (
        <ChartLine className="size-1/2" />
      ) : (
        (assetType === 'crypto' ? baseAsset(ticker) : ticker).slice(0, 3)
      )}
    </span>
  )
}
