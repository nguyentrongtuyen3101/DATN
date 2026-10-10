import { env } from '@/config/env'

import type { LatestPrice } from './types'

/*
 * Luồng giá realtime (SSE /stream/prices) dùng chung cho cả trang: mọi component đăng ký mã mình cần,
 * module giữ ĐÚNG 1 kết nối EventSource cho tập mã đó. Mỗi thẻ giá tự mở 1 kết nối sẽ vượt giới hạn
 * ~6 kết nối / máy chủ của trình duyệt (HTTP/1.1) và làm nghẽn mọi request API khác.
 * Tập mã đổi (vào / rời trang) -> đóng kết nối cũ, mở kết nối mới; EventSource tự kết nối lại khi rớt mạng.
 */

type Listener = (tick: LatestPrice) => void

// Khớp maxStreamSymbols của backend
const MAX_SYMBOLS = 50
// Gom nhiều lần đăng ký / huỷ liên tiếp (lúc render trang) thành 1 lần mở kết nối
const RECONNECT_DELAY_MS = 150

const listeners = new Map<string, Set<Listener>>()
let source: EventSource | null = null
let connectedKey = ''
let timer: ReturnType<typeof setTimeout> | undefined

function connect() {
  const tickers = [...listeners.keys()].sort()
  if (tickers.length > MAX_SYMBOLS) {
    console.warn(
      `Luồng giá chỉ nhận tối đa ${MAX_SYMBOLS} mã, bỏ bớt ${tickers.length - MAX_SYMBOLS} mã`,
    )
  }
  const key = tickers.slice(0, MAX_SYMBOLS).join(',')
  if (key === connectedKey) return

  source?.close()
  source = null
  connectedKey = key
  if (!key) return

  const url = new URL(`${env.apiBaseUrl}/stream/prices`, window.location.origin)
  url.searchParams.set('symbols', key)
  source = new EventSource(url)
  source.addEventListener('price', (event) => {
    const tick = JSON.parse((event as MessageEvent<string>).data) as LatestPrice
    listeners.get(tick.ticker)?.forEach((listener) => listener(tick))
  })
}

function scheduleConnect() {
  clearTimeout(timer)
  timer = setTimeout(connect, RECONNECT_DELAY_MS)
}

/** Nhận giá realtime của 1 mã; gọi hàm trả về để huỷ. */
export function subscribeLivePrice(ticker: string, listener: Listener): () => void {
  let set = listeners.get(ticker)
  if (!set) {
    set = new Set()
    listeners.set(ticker, set)
  }
  set.add(listener)
  scheduleConnect()

  return () => {
    set.delete(listener)
    if (set.size === 0) listeners.delete(ticker)
    scheduleConnect()
  }
}
