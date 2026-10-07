package rabbitmq

type PriceMessageDTO struct {
	Symbol     string  `json:"symbol"`
	Price      float64 `json:"price"`
	Volume     float64 `json:"volume"`
	Source     string  `json:"source"`
	RecordedAt string  `json:"recorded_at"`
}
