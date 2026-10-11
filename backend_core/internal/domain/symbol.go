package domain

import "context"

type Symbol struct {
	ID        string
	Ticker    string
	Name      string
	AssetType string
	Exchange  string
	IsActive  bool
	IsTracked bool // đang được lấy giá định kỳ (thuộc watchlist của Data_Collector)
	// VolumeRank: hạng khối lượng giao dịch 24h trong loại tài sản (1 = lớn nhất), nil = không có (cổ phiếu, chỉ số)
	VolumeRank *int32
}

// Loại tài sản, khớp CHECK constraint của cột symbols.asset_type.
const (
	AssetTypeStock  = "stock"
	AssetTypeCrypto = "crypto"
	AssetTypeIndex  = "index"
)

func IsValidAssetType(t string) bool {
	return t == AssetTypeStock || t == AssetTypeCrypto || t == AssetTypeIndex
}

// SymbolSyncResult là kết quả 1 lần đồng bộ danh mục mã.
type SymbolSyncResult struct {
	Upserted    int64 // số mã được thêm mới / cập nhật (và bật lại nếu từng bị ngừng)
	Deactivated int64 // số mã bị đánh dấu ngừng theo dõi vì không còn trong danh sách nguồn
}

type SymbolRepository interface {
	FindByTicker(ctx context.Context, ticker string) (*Symbol, error)
	FindAllActive(ctx context.Context) ([]Symbol, error)
	// TopByTradingValue: mã đang lấy giá có giá trị giao dịch (giá đóng x khối lượng của nến ngày) lớn nhất
	// trong phiên gần nhất có dữ liệu (trong 7 ngày qua), lớn -> nhỏ.
	TopByTradingValue(ctx context.Context, assetType string, limit int) ([]Symbol, error)
	Create(ctx context.Context, s *Symbol) error
	CountActive(ctx context.Context, assetType string) (int64, error)

	// SyncBatch upsert cả lô trong 1 transaction (giữ nguyên ID của mã đã có, mã có lại thì bật lại;
	// mã không kèm VolumeRank giữ hạng cũ).
	// deactivateAssetType khác rỗng: lô là danh sách ĐẦY ĐỦ của loại tài sản đó -> mã cùng loại không có
	// trong lô bị đánh dấu ngừng (is_active = false). Rỗng: chỉ upsert, không đụng mã khác.
	SyncBatch(ctx context.Context, symbols []Symbol, deactivateAssetType string) (SymbolSyncResult, error)
}
