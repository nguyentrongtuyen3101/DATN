import type { Timeframe } from './types'

/** Khung vẽ dự đoán: thời điểm dự đoán là ranh giới nến 5 phút, khung lớn hơn sẽ lệch cột. */
export const FORECAST_TIMEFRAMES: Timeframe[] = ['1m', '5m']

/** Backend trả tối đa 7 ngày dự đoán (MaxPredictionHours). */
const MAX_FORECAST_HOURS = 7 * 24

/**
 * Số giờ dự đoán cần lấy để phủ hết các nến đang hiện: cổ phiếu 300 nến 5 phút ~ 6 phiên (qua cả cuối tuần),
 * crypto ~ 25 giờ (-> 48 giờ). Dư 1 giờ rồi làm tròn lên theo ngày để khoá cache ít đổi (biểu đồ tải lại mỗi phút).
 */
export function forecastHoursFor(timeframe: Timeframe, candles: { time: string }[] | undefined) {
  const first = candles?.[0]
  const last = candles?.at(-1)
  if (!FORECAST_TIMEFRAMES.includes(timeframe) || !first || !last) return null
  const spanMs = Date.parse(last.time) - Date.parse(first.time) + 3_600_000
  return Math.min(Math.ceil(spanMs / 86_400_000) * 24, MAX_FORECAST_HOURS)
}
