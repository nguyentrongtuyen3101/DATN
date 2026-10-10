package rabbitmq

type PriceMessageDTO struct {
	Symbol     string   `json:"symbol"`
	Price      float64  `json:"price"`
	Open       *float64 `json:"open"` // null với index
	High       *float64 `json:"high"`
	Low        *float64 `json:"low"`
	Volume     float64  `json:"volume"`
	Source     string   `json:"source"`
	RecordedAt string   `json:"recorded_at"`
}
