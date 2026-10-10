package infrastructure

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/nguyentrongtuyen3101/backend_core/internal/config"
)

const (
	testKID      = "test-key"
	testClientID = "11111111-2222-3333-4444-555555555555"
	testOID      = "aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee"
	testName     = "Nguyễn Văn Test"
)

// fakeEntra giả lập tenant Entra: OpenID discovery + JWKS chứa khoá công khai RSA.
type fakeEntra struct {
	server *httptest.Server
	key    *rsa.PrivateKey
}

func newFakeEntra(t *testing.T) *fakeEntra {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	fe := &fakeEntra{key: key}

	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer":   fe.server.URL,
			"jwks_uri": fe.server.URL + "/keys",
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		b64 := base64.RawURLEncoding.EncodeToString
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": testKID,
			"n": b64(key.N.Bytes()),
			"e": b64(big.NewInt(int64(key.E)).Bytes()),
		}}})
	})
	fe.server = httptest.NewServer(mux)
	t.Cleanup(fe.server.Close)
	return fe
}

func (fe *fakeEntra) claims() jwt.MapClaims {
	return jwt.MapClaims{
		"iss":  fe.server.URL,
		"aud":  testClientID,
		"oid":  testOID,
		"name": testName,
		"exp":  time.Now().Add(time.Hour).Unix(),
		"iat":  time.Now().Unix(),
	}
}

func (fe *fakeEntra) sign(t *testing.T, claims jwt.MapClaims, key *rsa.PrivateKey) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = testKID
	signed, err := token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return signed
}

func TestEntraTokenVerifier(t *testing.T) {
	fe := newFakeEntra(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	verifier, err := NewEntraTokenVerifier(ctx, config.EntraConfig{IssuerURI: fe.server.URL + "/", Audience: testClientID})
	if err != nil {
		t.Fatalf("khởi tạo verifier lỗi: %v", err)
	}

	otherKey, _ := rsa.GenerateKey(rand.Reader, 2048)

	with := func(change func(jwt.MapClaims)) jwt.MapClaims {
		c := fe.claims()
		change(c)
		return c
	}

	cases := []struct {
		name    string
		token   string
		wantErr bool
	}{
		{"token hợp lệ", fe.sign(t, fe.claims(), fe.key), false},
		{"aud dạng api://<client id>", fe.sign(t, with(func(c jwt.MapClaims) { c["aud"] = "api://" + testClientID }), fe.key), false},
		{"hết hạn", fe.sign(t, with(func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() }), fe.key), true},
		{"thiếu exp", fe.sign(t, with(func(c jwt.MapClaims) { delete(c, "exp") }), fe.key), true},
		{"sai audience (token cấp cho app khác)", fe.sign(t, with(func(c jwt.MapClaims) { c["aud"] = "app-khac" }), fe.key), true},
		{"sai issuer (tenant khác)", fe.sign(t, with(func(c jwt.MapClaims) { c["iss"] = "https://tenant-khac/v2.0" }), fe.key), true},
		{"thiếu oid", fe.sign(t, with(func(c jwt.MapClaims) { delete(c, "oid") }), fe.key), true},
		{"ký bằng khoá không phải của tenant", fe.sign(t, fe.claims(), otherKey), true},
		{"alg none (không ký)", noneToken(t, fe.claims()), true},
		{"HS256 ký bằng khoá công khai", hs256Token(t, fe.claims(), fe.key), true},
		{"không phải JWT", "abc.def.ghi", true},
		{"chữ ký sửa bit đệm base64 (không chuẩn)", tamperPaddingBits(fe.sign(t, fe.claims(), fe.key)), true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			identity, err := verifier.Verify(ctx, tc.token)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("muốn lỗi nhưng token được chấp nhận (oid=%s)", identity.OID)
				}
				return
			}
			if err != nil {
				t.Fatalf("muốn hợp lệ nhưng lỗi: %v", err)
			}
			if identity.OID != testOID || identity.Name != testName {
				t.Fatalf("identity = %+v, muốn oid %s, name %s", identity, testOID, testName)
			}
		})
	}
}

func TestNewEntraTokenVerifier_IssuerMismatch(t *testing.T) {
	fe := newFakeEntra(t)
	// Server trả issuer là chính URL của nó; cấu hình thêm path -> discovery không khớp
	_, err := NewEntraTokenVerifier(context.Background(), config.EntraConfig{IssuerURI: fe.server.URL + "/sai", Audience: testClientID})
	if err == nil {
		t.Fatal("muốn lỗi khi ENTRA_ISSUER_URI sai")
	}
}

func noneToken(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodNone, claims).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// hs256Token: kiểu tấn công lấy khoá công khai (ai cũng có) làm secret HMAC.
func hs256Token(t *testing.T, claims jwt.MapClaims, key *rsa.PrivateKey) string {
	t.Helper()
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	token.Header["kid"] = testKID
	s, err := token.SignedString([]byte(strings.TrimSpace(key.N.String())))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// tamperPaddingBits đổi ký tự cuối của chữ ký sang ký tự có cùng 2 bit dữ liệu nhưng khác bit đệm
// (chữ ký RSA-2048 dài 342 ký tự base64url, ký tự cuối chỉ mang 2 bit dữ liệu).
func tamperPaddingBits(token string) string {
	next := map[byte]byte{'A': 'B', 'Q': 'R', 'g': 'h', 'w': 'x'}
	return token[:len(token)-1] + string(next[token[len(token)-1]])
}
