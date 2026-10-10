import { apiGet } from '@/lib/http'

import type { MarketSymbol, SymbolFilter } from './types'

export const getSymbols = (filter: SymbolFilter = {}) =>
  apiGet<MarketSymbol[]>('/symbols', { asset_type: filter.assetType, exchange: filter.exchange })
