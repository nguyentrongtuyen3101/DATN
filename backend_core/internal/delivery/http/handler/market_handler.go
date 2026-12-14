package handler

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/analytics"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/market"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// MarketHandler phục vụ các API đọc dữ liệu thị trường: symbol, giá, nến, chỉ báo kỹ thuật, dự đoán.
type MarketHandler struct {
	listSymbols    *market.ListSymbolsUsecase
	getLatestPrice *market.GetLatestPriceUsecase
	getCandles     *market.GetCandlesUsecase
	calcIndicator  *analytics.CalculateIndicatorUsecase
	getPredictions *market.GetPredictionsUsecase
	topSymbols     *market.TopSymbolsUsecase
	topSignals     *market.TopSignalsUsecase
	accuracy       *market.PredictionAccuracyUsecase
}

func NewMarketHandler(
	listSymbols *market.ListSymbolsUsecase,
	getLatestPrice *market.GetLatestPriceUsecase,
	getCandles *market.GetCandlesUsecase,
	calcIndicator *analytics.CalculateIndicatorUsecase,
	getPredictions *market.GetPredictionsUsecase,
	topSymbols *market.TopSymbolsUsecase,
	topSignals *market.TopSignalsUsecase,
	accuracy *market.PredictionAccuracyUsecase,
) *MarketHandler {
	return &MarketHandler{
		listSymbols:    listSymbols,
		getLatestPrice: getLatestPrice,
		getCandles:     getCandles,
		calcIndicator:  calcIndicator,
		getPredictions: getPredictions,
		topSymbols:     topSymbols,
		topSignals:     topSignals,
		accuracy:       accuracy,
	}
}

// ListSymbols - GET /api/v1/symbols?asset_type=stock&exchange=HOSE
func (h *MarketHandler) ListSymbols(c *gin.Context) {
	symbols, err := h.listSymbols.Handle(c.Request.Context(), market.ListSymbolsInput{
		AssetType: c.Query("asset_type"),
		Exchange:  c.Query("exchange"),
	})
	if err != nil {
		response.HandleError(c, err)
		return
	}

	data := make([]SymbolResponse, 0, len(symbols))
	for _, s := range symbols {
		data = append(data, toSymbolResponse(s))
	}
	response.Success(c, http.StatusOK, "", data)
}

// GetLatestPrice - GET /api/v1/prices/:symbol
func (h *MarketHandler) GetLatestPrice(c *gin.Context) {
	symbol, price, err := h.getLatestPrice.Handle(c.Request.Context(), c.Param("symbol"))
	if err != nil {
		response.HandleError(c, err)
		return
	}

	response.Success(c, http.StatusOK, "", LatestPriceResponse{
		Ticker:     symbol.Ticker,
		Price:      price.Price,
		Open:       price.Open,
		High:       price.High,
		Low:        price.Low,
		Volume:     price.Volume,
		Source:     price.Source,
		RecordedAt: price.RecordedAt,
	})
}

// GetCandles - GET /api/v1/candles/:symbol?tf=1h&n=200
// hoặc theo khoảng thời gian: ?tf=1d&from=2026-01-01T00:00:00+07:00&to=2026-02-01T00:00:00+07:00
func (h *MarketHandler) GetCandles(c *gin.Context) {
	var fieldErrs []apperror.FieldError
	limit := parseIntQuery(c, "n", &fieldErrs)
	from := parseTimeQuery(c, "from", &fieldErrs)
	to := parseTimeQuery(c, "to", &fieldErrs)
	if len(fieldErrs) > 0 {
		response.HandleError(c, apperror.Validation("Tham số không hợp lệ", fieldErrs))
		return
	}

	timeframe := c.DefaultQuery("tf", "1m")
	candles, err := h.getCandles.Handle(c.Request.Context(), market.GetCandlesInput{
		Ticker:    c.Param("symbol"),
		Timeframe: timeframe,
		Limit:     limit,
		From:      from,
		To:        to,
	})
	if err != nil {
		response.HandleError(c, err)
		return
	}

	data := CandleListResponse{Ticker: c.Param("symbol"), Timeframe: timeframe, Candles: make([]CandleResponse, 0, len(candles))}
	for _, candle := range candles {
		data.Candles = append(data.Candles, toCandleResponse(candle))
	}
	response.Success(c, http.StatusOK, "", data)
}

// GetIndicator - GET /api/v1/indicators/:symbol?type=rsi&tf=1h&n=200
// type: rsi (14), macd (12, 26, 9), bb (20, 2)
func (h *MarketHandler) GetIndicator(c *gin.Context) {
	var fieldErrs []apperror.FieldError
	limit := parseIntQuery(c, "n", &fieldErrs)
	if len(fieldErrs) > 0 {
		response.HandleError(c, apperror.Validation("Tham số không hợp lệ", fieldErrs))
		return
	}

	input := analytics.CalculateIndicatorInput{
		Ticker:    c.Param("symbol"),
		Timeframe: c.DefaultQuery("tf", "1m"),
		Type:      c.Query("type"),
		Limit:     limit,
	}
	points, err := h.calcIndicator.Handle(c.Request.Context(), input)
	if err != nil {
		response.HandleError(c, err)
		return
	}

	data := IndicatorResponse{
		Ticker:    input.Ticker,
		Timeframe: input.Timeframe,
		Type:      input.Type,
		Points:    make([]IndicatorPointResponse, 0, len(points)),
	}
	for _, p := range points {
		data.Points = append(data.Points, toIndicatorPointResponse(p))
	}
	response.Success(c, http.StatusOK, "", data)
}

// TopSymbols - GET /api/v1/symbols/top?asset_type=stock&n=10
// Mã có giá trị giao dịch lớn nhất phiên gần nhất, lớn -> nhỏ.
func (h *MarketHandler) TopSymbols(c *gin.Context) {
	var fieldErrs []apperror.FieldError
	limit := parseIntQuery(c, "n", &fieldErrs)
	if len(fieldErrs) > 0 {
		response.HandleError(c, apperror.Validation("Tham số không hợp lệ", fieldErrs))
		return
	}
	symbols, err := h.topSymbols.Handle(c.Request.Context(), market.TopSymbolsInput{
		AssetType: c.DefaultQuery("asset_type", "stock"), Limit: limit,
	})
	if err != nil {
		response.HandleError(c, err)
		return
	}
	data := make([]SymbolResponse, 0, len(symbols))
	for _, s := range symbols {
		data = append(data, toSymbolResponse(s))
	}
	response.Success(c, http.StatusOK, "", data)
}

// GetPredictions - GET /api/v1/predictions/:symbol?hours=24 hoặc ?from=2026-12-04T00:00:00Z
// Dự đoán của ML service có thời điểm từ (bây giờ - hours) - hoặc từ `from` nếu có - trở đi,
// gồm cả dự đoán đã tới hạn để so với giá thật.
func (h *MarketHandler) GetPredictions(c *gin.Context) {
	var fieldErrs []apperror.FieldError
	hours := parseIntQuery(c, "hours", &fieldErrs)
	from := parseTimeQuery(c, "from", &fieldErrs)
	if len(fieldErrs) > 0 {
		response.HandleError(c, apperror.Validation("Tham số không hợp lệ", fieldErrs))
		return
	}

	ticker := c.Param("symbol")
	predictions, err := h.getPredictions.Handle(c.Request.Context(), market.GetPredictionsInput{Ticker: ticker, Hours: hours, From: from})
	if err != nil {
		response.HandleError(c, err)
		return
	}

	data := PredictionListResponse{Ticker: ticker, Predictions: make([]PredictionResponse, 0, len(predictions))}
	for _, p := range predictions {
		data.Predictions = append(data.Predictions, toPredictionResponse(p))
	}
	response.Success(c, http.StatusOK, "", data)
}

// TopSignals - GET /api/v1/signals?n=8
// Mỗi mã 1 dự đoán còn hiệu lực, chênh lệch so với giá hiện tại mạnh nhất lên trước (trang chủ: Tín hiệu AI).
func (h *MarketHandler) TopSignals(c *gin.Context) {
	var fieldErrs []apperror.FieldError
	n := parseIntQuery(c, "n", &fieldErrs)
	if len(fieldErrs) > 0 {
		response.HandleError(c, apperror.Validation("Tham số không hợp lệ", fieldErrs))
		return
	}

	signals, err := h.topSignals.Handle(c.Request.Context(), n)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	data := make([]PredictionSignalResponse, 0, len(signals))
	for _, s := range signals {
		data = append(data, toPredictionSignalResponse(s))
	}
	response.Success(c, http.StatusOK, "", data)
}

// GetPredictionAccuracy - GET /api/v1/predictions/:symbol/accuracy?days=7
// Kiểm chứng dự đoán đã tới hạn so với giá thật: tỉ lệ đúng chiều, sai số, độ phủ của khoảng 80%.
func (h *MarketHandler) GetPredictionAccuracy(c *gin.Context) {
	var fieldErrs []apperror.FieldError
	days := parseIntQuery(c, "days", &fieldErrs)
	if len(fieldErrs) > 0 {
		response.HandleError(c, apperror.Validation("Tham số không hợp lệ", fieldErrs))
		return
	}
	ticker := c.Param("symbol")
	acc, usedDays, err := h.accuracy.Handle(c.Request.Context(), ticker, days)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "", toPredictionAccuracyResponse(ticker, usedDays, acc))
}

// parseIntQuery đọc query số nguyên dương, để trống = 0 (usecase tự dùng mặc định).
func parseIntQuery(c *gin.Context, key string, errs *[]apperror.FieldError) int {
	raw := c.Query(key)
	if raw == "" {
		return 0
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		*errs = append(*errs, apperror.FieldError{Field: key, Message: "Phải là số nguyên dương"})
		return 0
	}
	return v
}

// parseTimeQuery đọc query thời gian RFC3339 (vd 2026-10-09T09:00:00+07:00), để trống = nil.
func parseTimeQuery(c *gin.Context, key string, errs *[]apperror.FieldError) *time.Time {
	raw := c.Query(key)
	if raw == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		*errs = append(*errs, apperror.FieldError{Field: key, Message: "Phải theo định dạng RFC3339, vd 2026-10-09T09:00:00+07:00"})
		return nil
	}
	return &t
}
