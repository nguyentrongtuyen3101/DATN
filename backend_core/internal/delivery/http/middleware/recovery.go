package middleware

import (
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
)

func RecoveryMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("❌ PANIC recovered: %v", r)
				response.Fail(c, http.StatusInternalServerError, "Đã có lỗi xảy ra, vui lòng thử lại sau", nil)
				c.Abort()
			}
		}()
		c.Next()
	}
}
