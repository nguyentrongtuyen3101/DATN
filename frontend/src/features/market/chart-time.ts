import { TickMarkType, type Time, type UTCTimestamp } from 'lightweight-charts'

import type { Timeframe } from './types'

/*
 * lightweight-charts tính mọi mốc thời gian (đầu ngày, đầu tháng) theo UTC. Nến ngày của chứng khoán VN
 * mở lúc 00:00 giờ VN = 17:00 UTC hôm trước -> sẽ hiện lùi 1 ngày. Cách chuẩn là dịch timestamp sang
 * "giờ VN giả làm UTC" (+7h; Việt Nam không có giờ mùa hè nên độ lệch luôn cố định) và định dạng theo UTC.
 */
const VN_OFFSET_SECONDS = 7 * 60 * 60

export function toChartTime(iso: string): UTCTimestamp {
  return (Math.floor(Date.parse(iso) / 1000) + VN_OFFSET_SECONDS) as UTCTimestamp
}

// Mọi Time trong app đều tạo từ toChartTime (số giây) -> đổi ngược ra Date "giờ VN đã dịch"
const toDate = (time: Time) => new Date((time as number) * 1000)

const formatter = (locale: string, options: Intl.DateTimeFormatOptions) =>
  new Intl.DateTimeFormat(locale, { timeZone: 'UTC', hourCycle: 'h23', ...options })

/** Nhãn trên trục thời gian: năm / tháng / ngày / giờ tuỳ mức phóng to. */
export function createTickMarkFormatter(locale: string) {
  const year = formatter(locale, { year: 'numeric' })
  const month = formatter(locale, { month: 'short' })
  const day = formatter(locale, { day: '2-digit', month: '2-digit' })
  const time = formatter(locale, { hour: '2-digit', minute: '2-digit' })

  return (t: Time, type: TickMarkType) => {
    const date = toDate(t)
    switch (type) {
      case TickMarkType.Year:
        return year.format(date)
      case TickMarkType.Month:
        return month.format(date)
      case TickMarkType.DayOfMonth:
        return day.format(date)
      default:
        return time.format(date)
    }
  }
}

/** Nhãn thời gian ở con trỏ: nến ngày chỉ hiện ngày, khung nhỏ hơn hiện cả giờ. */
export function createCrosshairTimeFormatter(locale: string, timeframe: Timeframe) {
  const format = formatter(locale, {
    day: '2-digit',
    month: '2-digit',
    year: 'numeric',
    ...(timeframe === '1d' ? {} : { hour: '2-digit', minute: '2-digit' }),
  })
  return (t: Time) => format.format(toDate(t))
}
