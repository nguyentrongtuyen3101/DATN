import { apiGet } from '@/lib/http'

import type { MarketSymbol, SymbolFilter } from './types'

export const getSymbols = (filter: SymbolFilter = {}) =>
  apiGet<MarketSymbol[]>('/symbols', { asset_type: filter.assetType, exchange: filter.exchange })

/** Mã có giá trị giao dịch lớn nhất phiên gần nhất (trang chủ: cổ phiếu nổi bật), lớn -> nhỏ. */
export const getTopSymbols = (assetType: 'stock' | 'crypto', limit: number) =>
  apiGet<MarketSymbol[]>('/symbols/top', { asset_type: assetType, n: limit })
