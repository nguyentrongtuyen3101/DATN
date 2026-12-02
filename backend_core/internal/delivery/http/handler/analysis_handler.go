package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/analytics"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// AnalysisHandler: phân tích thị trường từ dữ liệu giá (công khai như giá / nến) - biến động bất thường, hồ sơ rủi ro.
type AnalysisHandler struct {
	anomalies *analytics.AnomaliesUsecase
	risk      *analytics.RiskUsecase
}

func NewAnalysisHandler(anomalies *analytics.AnomaliesUsecase, risk *analytics.RiskUsecase) *AnalysisHandler {
	return &AnalysisHandler{anomalies: anomalies, risk: risk}
}

// Anomalies - GET /api/v1/anomalies?n=12
func (h *AnalysisHandler) Anomalies(c *gin.Context) {
	var fieldErrs []apperror.FieldError
	n := parseIntQuery(c, "n", &fieldErrs)
	if len(fieldErrs) > 0 {
		response.HandleError(c, apperror.Validation("Tham số không hợp lệ", fieldErrs))
		return
	}
	items, err := h.anomalies.Handle(c.Request.Context(), n)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	data := make([]AnomalyResponse, 0, len(items))
	for _, a := range items {
		data = append(data, toAnomalyResponse(a))
	}
	response.Success(c, http.StatusOK, "", data)
}

// Risk - GET /api/v1/risk/:symbol
func (h *AnalysisHandler) Risk(c *gin.Context) {
	profile, err := h.risk.Get(c.Request.Context(), c.Param("symbol"))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "", toRiskProfileResponse(profile))
}
