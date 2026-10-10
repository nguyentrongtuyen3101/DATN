// Khớp handler.SymbolResponse của backend_core
export type AssetType = 'stock' | 'crypto' | 'index'

export type MarketSymbol = {
  ticker: string
  name: string
  assetType: AssetType
  exchange: string
  // Đang được lấy giá (mọi cổ phiếu qua streaming SSI, mọi chỉ số, mọi cặp crypto) - mã khác chỉ có trong danh mục
  tracked: boolean
  // Hạng khối lượng giao dịch 24h trong loại tài sản (1 = lớn nhất), null = không có (cổ phiếu, chỉ số).
  // API đã trả danh sách xếp theo hạng rồi tới mã.
  rank: number | null
}

export type SymbolFilter = {
  assetType?: AssetType
  exchange?: string
}
