package http

import (
	nethttp "net/http"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/handler"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/middleware"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// NewRouter khai báo toàn bộ route HTTP của Backend Core.
// authenticate (middleware.Authenticate) gắn người dùng vào request nếu có token; quyền từng nhóm route:
//   - Guest (không cần đăng nhập): danh sách mã, giá, nến, luồng giá realtime
//   - User: chỉ báo kỹ thuật, thông tin cá nhân
//   - Admin: nhóm /api/v1/admin (thêm khi có chức năng quản trị)
func NewRouter(market *handler.MarketHandler, stream *handler.StreamHandler, authenticate gin.HandlerFunc) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), middleware.RecoveryMiddleware())

	r.GET("/health", handler.HealthCheck)

	v1 := r.Group("/api/v1", authenticate)
	{
		v1.GET("/symbols", market.ListSymbols)
		v1.GET("/prices/:symbol", market.GetLatestPrice)
		v1.GET("/candles/:symbol", market.GetCandles)
		// Giá realtime (SSE) - công khai như /prices
		v1.GET("/stream/prices", stream.StreamPrices)
	}

	user := v1.Group("", middleware.RequireRole(domain.RoleUser))
	{
		user.GET("/me", handler.Me)
		user.GET("/indicators/:symbol", market.GetIndicator)
	}

	r.NoRoute(func(c *gin.Context) {
		response.Fail(c, nethttp.StatusNotFound, "Không tìm thấy endpoint "+c.Request.URL.Path, nil)
	})

	return r
}
