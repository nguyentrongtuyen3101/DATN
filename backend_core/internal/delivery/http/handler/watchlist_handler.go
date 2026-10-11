package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/middleware"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/watchlist"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// WatchlistHandler: danh sách mã yêu thích của người dùng đang đăng nhập. Thêm / bỏ đều trả về danh sách mới
// để frontend cập nhật luôn, không cần gọi lại GET.
type WatchlistHandler struct {
	uc *watchlist.Usecase
}

func NewWatchlistHandler(uc *watchlist.Usecase) *WatchlistHandler {
	return &WatchlistHandler{uc: uc}
}

// List - GET /api/v1/me/watchlist
func (h *WatchlistHandler) List(c *gin.Context) {
	h.respond(c, func(principalID string) ([]domain.Symbol, error) {
		return h.uc.List(c.Request.Context(), principalID)
	})
}

// Add - PUT /api/v1/me/watchlist/:symbol
func (h *WatchlistHandler) Add(c *gin.Context) {
	h.respond(c, func(principalID string) ([]domain.Symbol, error) {
		return h.uc.Add(c.Request.Context(), principalID, c.Param("symbol"))
	})
}

// Remove - DELETE /api/v1/me/watchlist/:symbol
func (h *WatchlistHandler) Remove(c *gin.Context) {
	h.respond(c, func(principalID string) ([]domain.Symbol, error) {
		return h.uc.Remove(c.Request.Context(), principalID, c.Param("symbol"))
	})
}

func (h *WatchlistHandler) respond(c *gin.Context, run func(principalID string) ([]domain.Symbol, error)) {
	principal, ok := middleware.PrincipalFrom(c)
	if !ok {
		response.HandleError(c, apperror.Unauthorized("Cần đăng nhập", nil))
		return
	}
	symbols, err := run(principal.ID)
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
