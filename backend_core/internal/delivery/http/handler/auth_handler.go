package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/middleware"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

type MeResponse struct {
	ID       string   `json:"id"`
	EntraOID string   `json:"entraOid"`
	Roles    []string `json:"roles"`
}

// Me - GET /api/v1/me
// Token Entra không chứa role (role lưu ở DB) -> frontend gọi API này sau khi đăng nhập
// để biết hiện/ẩn chức năng theo role.
func Me(c *gin.Context) {
	principal, ok := middleware.PrincipalFrom(c)
	if !ok {
		response.HandleError(c, apperror.Unauthorized("Cần đăng nhập", nil))
		return
	}

	response.Success(c, http.StatusOK, "", MeResponse{
		ID:       principal.ID,
		EntraOID: principal.EntraOID,
		Roles:    principal.Roles,
	})
}
