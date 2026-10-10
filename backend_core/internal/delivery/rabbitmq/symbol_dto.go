package rabbitmq

type SymbolItemDTO struct {
	Ticker    string `json:"ticker"`
	Name      string `json:"name"`
	AssetType string `json:"assetType"`
	Exchange  string `json:"exchange"`
	Tracked   bool   `json:"tracked"` // đang được lấy giá định kỳ
	Rank      *int32 `json:"rank"`    // hạng khối lượng 24h (crypto), thiếu = giữ hạng cũ
}

type SymbolListMessageDTO struct {
	Symbols []SymbolItemDTO `json:"symbols"`
	Source  string          `json:"source"`
	// AssetType + Complete: lô là danh sách ĐẦY ĐỦ của loại tài sản này -> backend ngừng các mã cùng loại
	// không còn trong lô. Message cũ không có 2 trường này -> chỉ thêm / cập nhật như trước.
	AssetType   string `json:"assetType"`
	Complete    bool   `json:"complete"`
	PublishedAt string `json:"publishedAt"`
}
