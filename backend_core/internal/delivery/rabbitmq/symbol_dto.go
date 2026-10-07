package rabbitmq

type SymbolItemDTO struct {
	Ticker    string `json:"ticker"`
	Name      string `json:"name"`
	AssetType string `json:"assetType"`
	Exchange  string `json:"exchange"`
}

type SymbolListMessageDTO struct {
	Symbols     []SymbolItemDTO `json:"symbols"`
	Source      string          `json:"source"`
	PublishedAt string          `json:"publishedAt"`
}
