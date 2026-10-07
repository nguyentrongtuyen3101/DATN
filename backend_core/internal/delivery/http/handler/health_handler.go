package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
)

func HealthCheck(c *gin.Context) {
	response.Success(c, http.StatusOK, "", gin.H{
		"status":  "ok",
		"service": "backend_core",
	})
}
