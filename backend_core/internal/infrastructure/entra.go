package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/MicahParks/keyfunc/v3"
	"github.com/golang-jwt/jwt/v5"

	"github.com/nguyentrongtuyen3101/backend_core/internal/config"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// tokenLeeway bù lệch giờ nhẹ giữa máy chủ và Entra khi kiểm tra exp/nbf.
const tokenLeeway = 30 * time.Second

// EntraTokenVerifier kiểm tra access token do Entra External ID cấp: chữ ký (khoá công khai lấy từ
// JWKS của tenant, tự làm mới khi Entra xoay khoá), issuer, audience, hạn dùng.
type EntraTokenVerifier struct {
	keyfunc   keyfunc.Keyfunc
	issuer    string
	audiences []string
}

// NewEntraTokenVerifier tải JWKS lần đầu ngay khi khởi tạo - lỗi cấu hình lộ ra lúc start thay vì
// lúc có request. ctx dùng để dừng goroutine làm mới khoá khi tắt service.
func NewEntraTokenVerifier(ctx context.Context, cfg config.EntraConfig) (*EntraTokenVerifier, error) {
	issuer := strings.TrimSuffix(cfg.IssuerURI, "/")

	jwksURI := cfg.JWKSURI
	if jwksURI == "" {
		var err error
		if jwksURI, err = discoverJWKSURI(ctx, issuer); err != nil {
			return nil, err
		}
	}

	kf, err := keyfunc.NewDefaultCtx(ctx, []string{jwksURI})
	if err != nil {
		return nil, fmt.Errorf("không tải được JWKS từ %s: %w", jwksURI, err)
	}

	// Entra cấp aud là client ID (token v2) hoặc "api://<client ID>" tuỳ cấu hình app -> chấp nhận cả 2
	audiences := []string{cfg.Audience}
	if !strings.HasPrefix(cfg.Audience, "api://") {
		audiences = append(audiences, "api://"+cfg.Audience)
	}

	log.Printf("✅ Xác thực Entra sẵn sàng (issuer %s)", issuer)
	return &EntraTokenVerifier{keyfunc: kf, issuer: issuer, audiences: audiences}, nil
}

// Verify trả về danh tính người dùng (oid, name) nếu token hợp lệ.
func (v *EntraTokenVerifier) Verify(ctx context.Context, rawToken string) (domain.TokenIdentity, error) {
	claims := jwt.MapClaims{}
	_, err := jwt.ParseWithClaims(rawToken, claims, v.keyfunc.KeyfuncCtx(ctx),
		jwt.WithValidMethods([]string{"RS256"}), // chặn "alg: none" và HS256 ký bằng khoá công khai
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience(v.audiences...),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(tokenLeeway),
		// Base64 chuẩn: ký tự cuối chữ ký có bit đệm, sửa bit đệm vẫn giải mã ra cùng chữ ký.
		// Không giả mạo được nội dung nhưng 1 token có nhiều dạng chuỗi -> chỉ chấp nhận dạng chuẩn.
		jwt.WithStrictDecoding(),
	)
	if err != nil {
		return domain.TokenIdentity{}, err
	}

	oid, _ := claims["oid"].(string)
	if oid == "" {
		return domain.TokenIdentity{}, errors.New("token không có claim oid")
	}
	name, _ := claims["name"].(string)
	return domain.TokenIdentity{OID: oid, Name: name}, nil
}

// discoverJWKSURI đọc OpenID configuration của tenant để lấy địa chỉ JWKS,
// đồng thời đối chiếu issuer để phát hiện sớm ENTRA_ISSUER_URI gõ sai.
func discoverJWKSURI(ctx context.Context, issuer string) (string, error) {
	url := issuer + "/.well-known/openid-configuration"

	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", fmt.Errorf("ENTRA_ISSUER_URI không hợp lệ: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("không gọi được %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s trả về HTTP %d - kiểm tra lại ENTRA_ISSUER_URI", url, resp.StatusCode)
	}

	var doc struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&doc); err != nil {
		return "", fmt.Errorf("không đọc được OpenID configuration: %w", err)
	}
	if strings.TrimSuffix(doc.Issuer, "/") != issuer {
		return "", fmt.Errorf("ENTRA_ISSUER_URI=%q không khớp issuer của tenant %q", issuer, doc.Issuer)
	}
	if doc.JWKSURI == "" {
		return "", errors.New("OpenID configuration không có jwks_uri")
	}
	return doc.JWKSURI, nil
}
