import type { AssetType } from './types'

/*
 * Nguồn logo (SSI / Binance không cung cấp API logo):
 *  - Crypto: bộ icon mã nguồn mở cryptocurrency-icons qua CDN jsDelivr; coin không có icon -> 404.
 *  - Cổ phiếu: kho logo của Simplize (nguồn không chính thức, có thể đổi / chặn bất kỳ lúc nào);
 *    mã không có logo -> 403. Không dùng finance.vietstock.vn vì mã thiếu logo vẫn trả ảnh GIF
 *    trong suốt kèm HTTP 200 -> thẻ <img> không báo lỗi để hiện chữ thay thế.
 *  - Chỉ số: không có logo riêng -> logo sở giao dịch quản lý chỉ số, lưu sẵn trong public/logos
 *    (chỉ 2 file, gần như không đổi; hnx.vn hay không truy cập được nên không dùng link trực tiếp).
 *    UPCoM do HNX vận hành -> dùng logo HNX. Sàn khác -> component hiện icon biểu đồ.
 * Ảnh lỗi -> SymbolLogo hiện chữ cái đầu của mã thay thế.
 */
const CRYPTO_ICON_BASE = 'https://cdn.jsdelivr.net/npm/cryptocurrency-icons@0.18.1/svg/color'
const STOCK_LOGO_BASE = 'https://cdn.simplize.vn/simplizevn/logo'
const EXCHANGE_LOGOS: Record<string, string> = {
  HOSE: '/logos/hose.png',
  HNX: '/logos/hnx.png',
  UPCOM: '/logos/hnx.png',
}

// Cặp giao dịch Binance = đồng gốc + đồng định giá (BTCUSDT = BTC + USDT) -> icon theo đồng gốc
const QUOTE_ASSETS = ['USDT', 'USDC', 'FDUSD', 'BUSD', 'BTC', 'ETH', 'BNB']

export function baseAsset(pair: string): string {
  const upper = pair.toUpperCase()
  const quote = QUOTE_ASSETS.find((q) => upper.endsWith(q) && upper.length > q.length)
  return quote ? upper.slice(0, -quote.length) : upper
}

export function symbolLogoUrl(
  ticker: string,
  assetType: AssetType,
  exchange?: string,
): string | null {
  switch (assetType) {
    case 'crypto':
      return `${CRYPTO_ICON_BASE}/${baseAsset(ticker).toLowerCase()}.svg`
    case 'stock':
      return `${STOCK_LOGO_BASE}/${encodeURIComponent(ticker.toUpperCase())}.jpeg`
    case 'index':
      return (exchange && EXCHANGE_LOGOS[exchange.toUpperCase()]) ?? null
  }
}
