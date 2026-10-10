package middleware

import (
	"context"
	"log"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

const (
	principalKey = "principal"
	identityKey  = "identity"
)

// TokenVerifier kiểm tra access token Entra, trả về oid + tên (infrastructure.EntraTokenVerifier).
type TokenVerifier interface {
	Verify(ctx context.Context, rawToken string) (domain.TokenIdentity, error)
}

// PrincipalResolver đổi oid thành Principal kèm role (usecase auth.ResolvePrincipalUsecase).
type PrincipalResolver interface {
	Handle(ctx context.Context, oid string) (*domain.Principal, error)
}

// Authenticate gắn Principal vào request nếu có token hợp lệ.
//   - Không gửi header Authorization -> Guest, đi tiếp (route cần đăng nhập sẽ bị RequireRole chặn).
//   - Gửi token nhưng sai/hết hạn -> 401 luôn, không hạ xuống Guest, để client biết phải đăng nhập lại.
//
// verifier nil nghĩa là chưa cấu hình Entra: chỉ dùng được API công khai.
func Authenticate(verifier TokenVerifier, resolver PrincipalResolver) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" {
			c.Next()
			return
		}

		scheme, rawToken, ok := strings.Cut(header, " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || rawToken == "" {
			abortWith(c, apperror.Unauthorized("Header Authorization phải có dạng: Bearer <token>", nil))
			return
		}

		if verifier == nil {
			abortWith(c, apperror.Unauthorized("Máy chủ chưa cấu hình xác thực Entra (ENTRA_ISSUER_URI, ENTRA_AUDIENCE)", nil))
			return
		}

		identity, err := verifier.Verify(c.Request.Context(), rawToken)
		if err != nil {
			log.Printf("⚠️ Token không hợp lệ: %v", err)
			abortWith(c, apperror.Unauthorized("Token không hợp lệ hoặc đã hết hạn", err))
			return
		}

		principal, err := resolver.Handle(c.Request.Context(), identity.OID)
		if err != nil {
			abortWith(c, err)
			return
		}

		c.Set(principalKey, principal)
		c.Set(identityKey, identity)
		c.Next()
	}
}

// RequireRole chỉ cho đi tiếp khi đã đăng nhập và có role yêu cầu. Phải đặt sau Authenticate.
// Role phân cấp Guest < User < Admin: admin luôn được qua, kể cả khi DB thiếu dòng role user.
func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		principal, ok := PrincipalFrom(c)
		if !ok {
			abortWith(c, apperror.Unauthorized("Cần đăng nhập để dùng chức năng này", nil))
			return
		}
		if !principal.HasRole(role) && !principal.HasRole(domain.RoleAdmin) {
			abortWith(c, apperror.Forbidden("Bạn không có quyền dùng chức năng này"))
			return
		}
		c.Next()
	}
}

// PrincipalFrom lấy người dùng hiện tại; ok = false nếu là Guest.
func PrincipalFrom(c *gin.Context) (*domain.Principal, bool) {
	v, exists := c.Get(principalKey)
	if !exists {
		return nil, false
	}
	principal, ok := v.(*domain.Principal)
	return principal, ok
}

// IdentityFrom lấy thông tin trong token của người dùng hiện tại; ok = false nếu là Guest.
func IdentityFrom(c *gin.Context) (domain.TokenIdentity, bool) {
	v, exists := c.Get(identityKey)
	if !exists {
		return domain.TokenIdentity{}, false
	}
	identity, ok := v.(domain.TokenIdentity)
	return identity, ok
}

func abortWith(c *gin.Context, err error) {
	response.HandleError(c, err)
	c.Abort()
}
