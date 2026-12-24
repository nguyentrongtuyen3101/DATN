import type { TFunction } from 'i18next'

import type { PredictionReason } from './types'

/** Hàm dịch nhận khoá động (khoá đặc trưng của ML service không biết trước lúc build). */
type DynamicT = (key: string, options?: Record<string, unknown>) => string

// Đặc trưng return của ML service: r_<số nến 5 phút>
const RETURN_FEATURE = /^r_(\d+)$/
// Xu hướng cả thị trường: mkt_r_<số nến 5 phút> (trung bình theo giá trị giao dịch của mọi mã cùng loại)
const MARKET_FEATURE = /^mkt_r_(\d+)$/
// Thứ Hai bất kỳ - mốc đổi số thứ trong tuần (0 = thứ Hai, như pandas) thành tên thứ theo ngôn ngữ
const A_MONDAY = Date.UTC(2026, 9, 12)

/**
 * Đổi 1 yếu tố đóng góp vào dự đoán (tên đặc trưng + giá trị) thành câu dễ hiểu theo ngôn ngữ đang chọn.
 * Ngưỡng diễn giải (RSI 30 / 70, vị trí trong dải Bollinger...) theo cách đọc chỉ báo thông dụng.
 */
export function describeReason(t: TFunction, reason: PredictionReason, locale: string): string {
  const tr = t as unknown as DynamicT
  const v = reason.value
  const pct = (fraction: number, digits = 2) =>
    new Intl.NumberFormat(locale, {
      style: 'percent',
      minimumFractionDigits: digits,
      maximumFractionDigits: digits,
    }).format(Math.abs(fraction))

  const ret = RETURN_FEATURE.exec(reason.feature)
  const market = MARKET_FEATURE.exec(reason.feature)
  const match = ret ?? market
  if (match) {
    return tr(market ? 'market.reasons.mkt' : 'market.reasons.r', {
      period: tr(`market.reasons.period_${match[1]}`, { defaultValue: `${Number(match[1]) * 5}m` }),
      dir: tr(v >= 0 ? 'market.reasons.up' : 'market.reasons.down'),
      pct: pct(Math.expm1(v)),
    })
  }

  switch (reason.feature) {
    case 'vol_12':
    case 'vol_48':
      return tr(`market.reasons.${reason.feature}`, { pct: pct(v) })
    case 'rsi_14': {
      const zone = v < 0.3 ? 'rsiLow' : v > 0.7 ? 'rsiHigh' : 'rsiMid'
      return tr('market.reasons.rsi_14', {
        value: Math.round(v * 100),
        zone: tr(`market.reasons.${zone}`),
      })
    }
    case 'macd_hist':
      return tr(v >= 0 ? 'market.reasons.macdPos' : 'market.reasons.macdNeg')
    case 'bb_pctb':
      return tr(
        v < 0.2
          ? 'market.reasons.bbLow'
          : v > 0.8
            ? 'market.reasons.bbHigh'
            : 'market.reasons.bbMid',
      )
    case 'range_pct':
      return tr('market.reasons.range_pct', { pct: pct(v) })
    case 'close_pos':
      return tr(
        v > 0.7
          ? 'market.reasons.closeHigh'
          : v < 0.3
            ? 'market.reasons.closeLow'
            : 'market.reasons.closeMid',
      )
    case 'dist_sma_48':
      return tr('market.reasons.dist_sma_48', {
        dir: tr(v >= 0 ? 'market.reasons.above' : 'market.reasons.below'),
        pct: pct(v),
      })
    case 'vol_z_48':
      return tr(
        v > 1.5
          ? 'market.reasons.volHigh'
          : v < -1.5
            ? 'market.reasons.volLow'
            : 'market.reasons.volMid',
      )
    case 'vol_ratio_12':
      return tr('market.reasons.vol_ratio_12', {
        dir: tr(v >= 0 ? 'market.reasons.above' : 'market.reasons.below'),
      })
    case 'time_of_day': {
      const minute = Math.round(v)
      const time = `${String(Math.floor(minute / 60)).padStart(2, '0')}:${String(minute % 60).padStart(2, '0')}`
      return tr('market.reasons.time_of_day', { time })
    }
    case 'dow': {
      const day = new Intl.DateTimeFormat(locale, { weekday: 'long', timeZone: 'UTC' }).format(
        new Date(A_MONDAY + Math.round(v) * 86_400_000),
      )
      return tr('market.reasons.dow', { day })
    }
    default:
      return tr('market.reasons.other', { feature: reason.feature, value: v.toFixed(3) })
  }
}
