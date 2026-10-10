package middleware

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// fakeVerifier: token chính là oid, riêng "bad" là token sai.
type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, raw string) (domain.TokenIdentity, error) {
	if raw == "bad" {
		return domain.TokenIdentity{}, errors.New("chữ ký sai")
	}
	return domain.TokenIdentity{OID: raw, Name: "Tên " + raw}, nil
}

// fakeResolver: oid "admin-oid" có role admin (thiếu role user, để kiểm tra admin vẫn qua route user),
// "db-down" giả lập DB lỗi, còn lại là user.
type fakeResolver struct{}

func (fakeResolver) Handle(_ context.Context, oid string) (*domain.Principal, error) {
	switch oid {
	case "admin-oid":
		return &domain.Principal{ID: "p-admin", EntraOID: oid, Roles: []string{domain.RoleAdmin}}, nil
	case "db-down":
		return nil, apperror.Internal("Không đọc được thông tin người dùng", errors.New("connection refused"))
	default:
		return &domain.Principal{ID: "p-" + oid, EntraOID: oid, Roles: []string{domain.RoleUser}}, nil
	}
}

func newTestRouter(verifier TokenVerifier) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	ok := func(c *gin.Context) {
		who := "guest"
		if p, found := PrincipalFrom(c); found {
			who = p.ID
		}
		c.String(http.StatusOK, who)
	}

	api := r.Group("/api", Authenticate(verifier, fakeResolver{}))
	api.GET("/public", ok)
	api.GET("/user", RequireRole(domain.RoleUser), ok)
	api.GET("/admin", RequireRole(domain.RoleAdmin), ok)
	return r
}

func TestAuthorizationMatrix(t *testing.T) {
	router := newTestRouter(fakeVerifier{})

	cases := []struct {
		name     string
		path     string
		header   string
		wantCode int
		wantBody string // chỉ kiểm tra khi 200
	}{
		{"guest xem route công khai", "/api/public", "", 200, "guest"},
		{"guest vào route user", "/api/user", "", 401, ""},
		{"guest vào route admin", "/api/admin", "", 401, ""},

		{"user xem route công khai (nhận diện được user)", "/api/public", "Bearer u1", 200, "p-u1"},
		{"user vào route user", "/api/user", "Bearer u1", 200, "p-u1"},
		{"user vào route admin", "/api/admin", "Bearer u1", 403, ""},

		{"admin vào route admin", "/api/admin", "Bearer admin-oid", 200, "p-admin"},
		{"admin vào route user dù DB thiếu role user", "/api/user", "Bearer admin-oid", 200, "p-admin"},

		{"token sai ở route công khai -> 401, không hạ xuống guest", "/api/public", "Bearer bad", 401, ""},
		{"sai định dạng header", "/api/public", "Token u1", 401, ""},
		{"Bearer rỗng", "/api/public", "Bearer ", 401, ""},
		{"scheme viết thường vẫn nhận", "/api/user", "bearer u1", 200, "p-u1"},
		{"DB lỗi khi tra role -> 500", "/api/user", "Bearer db-down", 500, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.header != "" {
				req.Header.Set("Authorization", tc.header)
			}
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)

			if w.Code != tc.wantCode {
				t.Fatalf("HTTP %d, muốn %d (body: %s)", w.Code, tc.wantCode, w.Body.String())
			}
			if tc.wantCode == 200 && w.Body.String() != tc.wantBody {
				t.Fatalf("body = %q, muốn %q", w.Body.String(), tc.wantBody)
			}
		})
	}
}

func TestAuthenticate_NotConfigured(t *testing.T) {
	router := newTestRouter(nil) // chưa cấu hình Entra

	for path, wantCode := range map[string]int{"/api/public": 200, "/api/user": 401} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != wantCode {
			t.Errorf("%s không token: HTTP %d, muốn %d", path, w.Code, wantCode)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/api/public", nil)
	req.Header.Set("Authorization", "Bearer u1")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != 401 {
		t.Errorf("gửi token khi chưa cấu hình Entra: HTTP %d, muốn 401", w.Code)
	}
}
