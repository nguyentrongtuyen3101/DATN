package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

const (
	// maxStreamSymbols: giới hạn số mã mỗi kết nối (trang chủ ~15 thẻ giá) để 1 client không đăng ký cả danh mục
	maxStreamSymbols = 50
	// heartbeatInterval: gửi dòng chú thích định kỳ để proxy / trình duyệt không cắt kết nối "im lặng"
	heartbeatInterval = 15 * time.Second
)

// PriceSubscriber là nơi nhận tick realtime (infrastructure.PriceHub).
type PriceSubscriber interface {
	Subscribe(tickers []string) (<-chan domain.PriceTick, func())
}

type StreamHandler struct {
	hub PriceSubscriber
}

func NewStreamHandler(hub PriceSubscriber) *StreamHandler {
	return &StreamHandler{hub: hub}
}

// StreamPrices - GET /api/v1/stream/prices?symbols=BTCUSDT,ETHUSDT
// Server-Sent Events: mỗi khi backend lưu giá mới của mã đang nghe -> gửi "event: price" với data cùng
// định dạng /prices/:symbol. Trình duyệt dùng EventSource, tự kết nối lại khi rớt mạng.
func (h *StreamHandler) StreamPrices(c *gin.Context) {
	tickers := parseSymbolsParam(c.Query("symbols"))
	if len(tickers) == 0 || len(tickers) > maxStreamSymbols {
		response.HandleError(c, apperror.Validation("Tham số không hợp lệ", []apperror.FieldError{
			{Field: "symbols", Message: fmt.Sprintf("Cần 1-%d mã, cách nhau bằng dấu phẩy", maxStreamSymbols)},
		}))
		return
	}

	ticks, cancel := h.hub.Subscribe(tickers)
	defer cancel()

	w := c.Writer
	header := w.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("Cache-Control", "no-cache")
	header.Set("Connection", "keep-alive")
	header.Set("X-Accel-Buffering", "no") // Nginx: không gom buffer, đẩy từng sự kiện ngay
	w.WriteHeader(http.StatusOK)
	// Gửi ngay 1 dòng để trình duyệt / proxy nhận header và coi là đã kết nối
	fmt.Fprint(w, ": connected\n\n")
	w.Flush()

	heartbeat := time.NewTicker(heartbeatInterval)
	defer heartbeat.Stop()

	for {
		select {
		case <-c.Request.Context().Done(): // client đóng trang / mất mạng
			return
		case tick, ok := <-ticks:
			if !ok { // server đang tắt
				return
			}
			data, err := json.Marshal(toLatestPriceResponse(tick))
			if err != nil {
				log.Printf("⚠️ Không mã hoá được tick %s: %v", tick.Ticker, err)
				continue
			}
			fmt.Fprintf(w, "event: price\ndata: %s\n\n", data)
			w.Flush()
		case <-heartbeat.C:
			fmt.Fprint(w, ": ping\n\n")
			w.Flush()
		}
	}
}

// parseSymbolsParam tách "A, B,A" -> [A B]: bỏ khoảng trắng, phần tử rỗng, mã trùng; giữ hoa / thường (HNXIndex).
func parseSymbolsParam(raw string) []string {
	seen := map[string]bool{}
	var tickers []string
	for _, t := range strings.Split(raw, ",") {
		if t = strings.TrimSpace(t); t != "" && !seen[t] {
			seen[t] = true
			tickers = append(tickers, t)
		}
	}
	return tickers
}

func toLatestPriceResponse(t domain.PriceTick) LatestPriceResponse {
	return LatestPriceResponse{
		Ticker: t.Ticker, Price: t.Price, Open: t.Open, High: t.High, Low: t.Low,
		Volume: t.Volume, Source: t.Source, RecordedAt: t.RecordedAt,
	}
}
