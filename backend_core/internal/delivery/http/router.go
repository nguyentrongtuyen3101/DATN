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
//   - User: chỉ báo kỹ thuật, dự đoán giá (ML), danh sách yêu thích, hồ sơ cá nhân (lưu trên Entra)
//   - Admin: nhóm /api/v1/admin - quản lý người dùng / role, trạng thái hệ thống
func NewRouter(
	market *handler.MarketHandler,
	stream *handler.StreamHandler,
	watchlist *handler.WatchlistHandler,
	adminHandler *handler.AdminHandler,
	profileHandler *handler.ProfileHandler,
	analysis *handler.AnalysisHandler,
	authenticate gin.HandlerFunc,
) *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), middleware.RecoveryMiddleware())

	r.GET("/health", handler.HealthCheck)

	v1 := r.Group("/api/v1", authenticate)
	{
		v1.GET("/symbols", market.ListSymbols)
		v1.GET("/symbols/top", market.TopSymbols)
		v1.GET("/prices/:symbol", market.GetLatestPrice)
		v1.GET("/candles/:symbol", market.GetCandles)
		v1.GET("/anomalies", analysis.Anomalies)
		v1.GET("/risk/:symbol", analysis.Risk)
		// Giá realtime (SSE) - công khai như /prices
		v1.GET("/stream/prices", stream.StreamPrices)
	}

	user := v1.Group("", middleware.RequireRole(domain.RoleUser))
	{
		user.GET("/me", handler.Me)
		user.GET("/indicators/:symbol", market.GetIndicator)
		user.GET("/predictions/:symbol", market.GetPredictions)
		user.GET("/predictions/:symbol/accuracy", market.GetPredictionAccuracy)
		user.GET("/signals", market.TopSignals)
		user.GET("/me/watchlist", watchlist.List)
		user.PUT("/me/watchlist/:symbol", watchlist.Add)
		user.DELETE("/me/watchlist/:symbol", watchlist.Remove)
		user.GET("/me/profile", profileHandler.Get)
		user.PATCH("/me/profile", profileHandler.Update)
	}

	adminGroup := v1.Group("/admin", middleware.RequireRole(domain.RoleAdmin))
	{
		adminGroup.GET("/users", adminHandler.ListUsers)
		adminGroup.PUT("/users/:id/roles/:role", adminHandler.GrantRole)
		adminGroup.DELETE("/users/:id/roles/:role", adminHandler.RevokeRole)
		adminGroup.GET("/system", adminHandler.SystemStatus)
		adminGroup.GET("/user-stats", adminHandler.UserStats)
		adminGroup.GET("/ml", adminHandler.MLStatus)
	}

	r.NoRoute(func(c *gin.Context) {
		response.Fail(c, nethttp.StatusNotFound, "Không tìm thấy endpoint "+c.Request.URL.Path, nil)
	})

	return r
}
