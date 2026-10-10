import type { AssetType } from '@/features/symbols'

import type { Candle, LatestPrice, PriceChange } from './types'

export const VN_TIMEZONE = 'Asia/Ho_Chi_Minh'

/**
 * % thay đổi của giá hiện tại so với phiên trước, dựa trên nến ngày (cũ -> mới).
 * Chưa có nến phiên trước thì so với giá mở cửa của phiên hiện tại.
 */
export function computeChange(price: number, dailyCandles: Candle[]): PriceChange | null {
  const n = dailyCandles.length
  if (n === 0) return null

  const reference = n >= 2 ? dailyCandles[n - 2].close : dailyCandles[n - 1].open
  if (!reference) return null

  const change = price - reference
  return {
    change,
    percent: (change / reference) * 100,
    reference: n >= 2 ? 'previous-close' : 'open',
  }
}

// Ngày theo giờ VN (số ngày kể từ epoch) - nến 1d của backend mở lúc 00:00 +07 cho mọi loại tài sản
const vnDay = (iso: string) => Math.floor((Date.parse(iso) / 1000 + 7 * 60 * 60) / 86_400)

/**
 * Số liệu phiên (nến ngày) cập nhật theo giá realtime: cao / thấp / đóng lấy thêm từ tick mới nhất nếu tick
 * cùng ngày với nến. Khối lượng giữ nguyên: tick chỉ mang khối lượng của nến 1 phút, cộng dồn sẽ tính trùng.
 * Tick đã sang ngày mới mà nến ngày chưa kịp gộp -> trả nguyên nến cũ, lần tải lại kế tiếp sẽ có nến mới.
 */
export function mergeSessionWithQuote(
  session: Candle | undefined,
  quote: LatestPrice | null | undefined,
) {
  if (!session || !quote || vnDay(quote.recordedAt) !== vnDay(session.time)) return session
  return {
    ...session,
    high: Math.max(session.high, quote.high ?? quote.price, quote.price),
    low: Math.min(session.low, quote.low ?? quote.price, quote.price),
    close: quote.price,
  }
}

/** Cổ phiếu: VND không lẻ; index: 2 số lẻ; crypto (USDT): 2 số lẻ, coin giá nhỏ hiện nhiều số lẻ hơn. */
export function priceDigits(value: number, assetType: AssetType): number {
  return assetType === 'stock' ? 0 : assetType === 'crypto' && Math.abs(value) < 1 ? 6 : 2
}

export function formatPrice(value: number, assetType: AssetType, locale: string): string {
  const digits = priceDigits(value, assetType)
  return new Intl.NumberFormat(locale, {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  }).format(value)
}

/** +1,23% / -0,45% / 0,00% theo locale (dấu + chỉ hiện khi tăng). */
export function formatPercent(percent: number, locale: string): string {
  const number = new Intl.NumberFormat(locale, {
    minimumFractionDigits: 2,
    maximumFractionDigits: 2,
    signDisplay: 'exceptZero',
  }).format(percent)
  return `${number}%`
}

export function formatTime(iso: string, locale: string): string {
  return new Intl.DateTimeFormat(locale, {
    timeZone: VN_TIMEZONE,
    hour: '2-digit',
    minute: '2-digit',
  }).format(new Date(iso))
}

export type MarketSessionStatus = 'preOpen' | 'open' | 'break' | 'closed'

/**
 * Phiên giao dịch chứng khoán Việt Nam theo giờ VN (chưa tính ngày lễ):
 * sáng 9:00-11:30, nghỉ trưa, chiều 13:00-14:45, thứ 2 - thứ 6.
 * Trả về mã trạng thái; nhãn hiển thị lấy từ file dịch market.session.<status>.
 */
export function getVnMarketSession(now: Date = new Date()): MarketSessionStatus {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: VN_TIMEZONE,
    weekday: 'short',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(now)
  const get = (type: string) => parts.find((p) => p.type === type)?.value ?? ''
  const minutes = Number(get('hour')) * 60 + Number(get('minute'))

  if (get('weekday') === 'Sat' || get('weekday') === 'Sun') return 'closed'
  if (minutes < 9 * 60) return 'preOpen'
  if (minutes < 11 * 60 + 30) return 'open'
  if (minutes < 13 * 60) return 'break'
  if (minutes < 14 * 60 + 45) return 'open'
  return 'closed'
}

/** Khối lượng rút gọn theo locale: 1,2 Tr / 1.2M / 120万. */
export function formatVolume(value: number, locale: string): string {
  return new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 2 }).format(
    value,
  )
}
