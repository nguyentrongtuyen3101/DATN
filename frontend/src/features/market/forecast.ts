import type { Timeframe } from './types'

/** Khung vẽ dự đoán: thời điểm dự đoán là ranh giới nến 5 phút, khung lớn hơn sẽ lệch cột. */
export const FORECAST_TIMEFRAMES: Timeframe[] = ['1m', '5m']

const DAY_MS = 86_400_000

/**
 * Mốc `from` để lấy dự đoán phủ hết các nến đang hiện: thời điểm nến đầu tiên, làm tròn xuống đầu ngày (UTC)
 * để khoá cache chỉ đổi mỗi ngày một lần (biểu đồ tải lại mỗi phút, nến đầu trượt mỗi 5 phút).
 * Tính theo nến chứ không theo "bây giờ": cổ phiếu sau cuối tuần / nghỉ lễ vẫn đủ dự đoán cho các phiên cũ.
 * Khung không vẽ dự đoán hoặc chưa có nến -> null (không tải).
 */
export function forecastFromFor(timeframe: Timeframe, candles: { time: string }[] | undefined) {
  const first = candles?.[0]
  if (!FORECAST_TIMEFRAMES.includes(timeframe) || !first) return null
  const day = Math.floor(Date.parse(first.time) / DAY_MS) * DAY_MS
  return new Date(day).toISOString().replace('.000Z', 'Z')
}
