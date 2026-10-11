package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

const (
	// Graph chỉ cho tối đa 15 giá trị trong toán tử "in" của $filter
	graphFilterChunk = 15
	graphCacheTTL    = 10 * time.Minute
)

// oid Entra luôn là GUID - chỉ nhận đúng định dạng này trước khi ghép vào $filter / URL (chặn chèn ký tự lạ)
var guidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// Tên các custom user attribute tạo trên Entra (External Identities -> Custom user attributes)
const (
	attrMarket     = "InvestmentMarket"
	attrExperience = "InvestmentExperience"
	attrRisk       = "RiskAppetite"
	attrGender     = "Gender"
	attrBirthYear  = "BirthYear"
	attrEmailOptIn = "EmailOptIn"
	attrAvatarID   = "AvatarId"
)

type cachedProfile struct {
	profile domain.UserProfile
	found   bool
	expires time.Time
}

// GraphDirectory đọc / sửa hồ sơ người dùng trên Entra qua Microsoft Graph, token app-only (client credentials).
// App registration cần quyền Application "User.ReadWrite.All" (chỉ đọc: "User.Read.All") đã được admin consent.
// Hồ sơ được đệm graphCacheTTL; sửa hồ sơ thì xoá đệm của người đó.
type GraphDirectory struct {
	tokenURL     string
	graphURL     string
	clientID     string
	clientSecret string
	// Tiền tố tên custom attribute trên Graph: extension_<client id của b2c-extensions-app, bỏ dấu ->_
	extPrefix string
	client    *http.Client
	now       func() time.Time

	mu          sync.Mutex
	accessToken string
	tokenExpiry time.Time
	cache       map[string]cachedProfile
}

// NewGraphDirectory: extensionsAppID để trống thì chỉ đọc / sửa các thuộc tính có sẵn (tên, email, tỉnh / thành).
func NewGraphDirectory(tenantID, clientID, clientSecret, extensionsAppID string) *GraphDirectory {
	prefix := ""
	if id := strings.ReplaceAll(strings.TrimSpace(extensionsAppID), "-", ""); id != "" {
		prefix = "extension_" + id + "_"
	}
	return &GraphDirectory{
		tokenURL:     "https://login.microsoftonline.com/" + url.PathEscape(tenantID) + "/oauth2/v2.0/token",
		graphURL:     "https://graph.microsoft.com/v1.0",
		clientID:     clientID,
		clientSecret: clientSecret,
		extPrefix:    prefix,
		client:       &http.Client{Timeout: 10 * time.Second},
		now:          time.Now,
		cache:        make(map[string]cachedProfile),
	}
}

func (g *GraphDirectory) ext(name string) string { return g.extPrefix + name }

// Lookup (domain.UserDirectory): chỉ tên + email, cho danh sách người dùng ở trang quản trị.
func (g *GraphDirectory) Lookup(ctx context.Context, oids []string) (map[string]domain.DirectoryUser, error) {
	profiles, err := g.Profiles(ctx, oids)
	out := make(map[string]domain.DirectoryUser, len(profiles))
	for oid, p := range profiles {
		out[oid] = domain.DirectoryUser{DisplayName: p.DisplayName, Email: p.Email, AvatarID: p.AvatarID}
	}
	return out, err
}

func (g *GraphDirectory) Profiles(ctx context.Context, oids []string) (map[string]domain.UserProfile, error) {
	out := make(map[string]domain.UserProfile, len(oids))
	var missing []string

	g.mu.Lock()
	now := g.now()
	for _, oid := range oids {
		if !guidPattern.MatchString(oid) {
			continue
		}
		if c, ok := g.cache[oid]; ok && now.Before(c.expires) {
			if c.found {
				out[oid] = c.profile
			}
			continue
		}
		missing = append(missing, oid)
	}
	g.mu.Unlock()

	for start := 0; start < len(missing); start += graphFilterChunk {
		chunk := missing[start:min(start+graphFilterChunk, len(missing))]
		profiles, err := g.fetch(ctx, chunk)
		if err != nil {
			return out, err // trả phần đã tra được (từ đệm / lô trước) kèm lỗi
		}
		g.mu.Lock()
		expires := g.now().Add(graphCacheTTL)
		for _, oid := range chunk {
			p, found := profiles[oid]
			g.cache[oid] = cachedProfile{profile: p, found: found, expires: expires} // đệm cả "không tìm thấy"
			if found {
				out[oid] = p
			}
		}
		g.mu.Unlock()
	}
	return out, nil
}

func (g *GraphDirectory) selectFields() string {
	fields := []string{"id", "displayName", "mail", "otherMails", "identities", "createdDateTime", "city"}
	if g.extPrefix != "" {
		for _, a := range []string{attrMarket, attrExperience, attrRisk, attrGender, attrBirthYear, attrEmailOptIn, attrAvatarID} {
			fields = append(fields, g.ext(a))
		}
	}
	return strings.Join(fields, ",")
}

type graphIdentity struct {
	SignInType       string `json:"signInType"`
	Issuer           string `json:"issuer"`
	IssuerAssignedID string `json:"issuerAssignedId"`
}

// toProfile đọc 1 user của Graph; custom attribute có tên động nên giải mã qua map.
func (g *GraphDirectory) toProfile(raw map[string]json.RawMessage) (string, domain.UserProfile) {
	str := func(key string) string {
		var s string
		_ = json.Unmarshal(raw[key], &s)
		return s
	}
	var p domain.UserProfile
	p.DisplayName = str("displayName")
	p.City = str("city")
	if t, err := time.Parse(time.RFC3339, str("createdDateTime")); err == nil {
		p.CreatedAt = &t
	}

	var identities []graphIdentity
	_ = json.Unmarshal(raw["identities"], &identities)
	var otherMails []string
	_ = json.Unmarshal(raw["otherMails"], &otherMails)
	p.Email = str("mail")
	seen := map[string]bool{}
	for _, id := range identities {
		method := ""
		switch {
		case id.SignInType == "emailAddress":
			method = "email"
			// Tài khoản email + mật khẩu của External ID lưu email đăng nhập ở đây, "mail" thường trống
			if p.Email == "" {
				p.Email = id.IssuerAssignedID
			}
		case id.SignInType == "federated":
			method = strings.TrimSuffix(strings.ToLower(id.Issuer), ".com")
		}
		if method != "" && !seen[method] {
			seen[method] = true
			p.SignInMethods = append(p.SignInMethods, method)
		}
	}
	if p.Email == "" && len(otherMails) > 0 {
		p.Email = otherMails[0]
	}

	if g.extPrefix != "" {
		p.InvestmentMarket = str(g.ext(attrMarket))
		p.InvestmentExperience = str(g.ext(attrExperience))
		p.RiskAppetite = str(g.ext(attrRisk))
		p.Gender = str(g.ext(attrGender))
		p.AvatarID = str(g.ext(attrAvatarID))
		var year int
		if json.Unmarshal(raw[g.ext(attrBirthYear)], &year) == nil && year > 0 {
			p.BirthYear = &year
		}
		var optIn bool
		if v, ok := raw[g.ext(attrEmailOptIn)]; ok && string(v) != "null" && json.Unmarshal(v, &optIn) == nil {
			p.EmailOptIn = &optIn
		}
	}
	return str("id"), p
}

func (g *GraphDirectory) fetch(ctx context.Context, oids []string) (map[string]domain.UserProfile, error) {
	quoted := make([]string, len(oids))
	for i, oid := range oids {
		quoted[i] = "'" + oid + "'"
	}
	query := url.Values{}
	query.Set("$filter", "id in ("+strings.Join(quoted, ",")+")")
	query.Set("$select", g.selectFields())
	query.Set("$top", fmt.Sprint(graphFilterChunk))

	resp, err := g.do(ctx, http.MethodGet, "/users?"+query.Encode(), nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	// Graph đổi "id in ('x')" chỉ 1 giá trị thành lấy theo id -> oid không còn trên Entra (tài khoản đã xoá) trả
	// 404 thay vì danh sách rỗng như khi lọc nhiều oid. Đó là "không tìm thấy", không phải lỗi.
	if resp.StatusCode == http.StatusNotFound && len(oids) == 1 {
		return map[string]domain.UserProfile{}, nil
	}
	if err := graphError(resp); err != nil {
		return nil, err
	}

	var body struct {
		Value []map[string]json.RawMessage `json:"value"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("không đọc được kết quả Microsoft Graph: %w", err)
	}
	out := make(map[string]domain.UserProfile, len(body.Value))
	for _, raw := range body.Value {
		id, p := g.toProfile(raw)
		out[id] = p
	}
	return out, nil
}

// UpdateProfile PATCH /users/{oid}: chỉ gửi trường được sửa; chuỗi rỗng / năm sinh 0 -> null (xoá giá trị).
func (g *GraphDirectory) UpdateProfile(ctx context.Context, oid string, u domain.ProfileUpdate) error {
	if !guidPattern.MatchString(oid) {
		return fmt.Errorf("oid không hợp lệ: %w", domain.ErrNotFound)
	}
	patch := map[string]any{}
	setStr := func(key string, v *string) {
		if v == nil {
			return
		}
		if *v == "" {
			patch[key] = nil
		} else {
			patch[key] = *v
		}
	}
	setStr("displayName", u.DisplayName)
	setStr("city", u.City)
	if u.InvestmentMarket != nil || u.InvestmentExperience != nil || u.RiskAppetite != nil ||
		u.Gender != nil || u.BirthYear != nil || u.EmailOptIn != nil || u.AvatarID != nil {
		if g.extPrefix == "" {
			return fmt.Errorf("chưa cấu hình ENTRA_EXTENSIONS_APP_ID nên chưa lưu được thuộc tính tự tạo")
		}
		setStr(g.ext(attrMarket), u.InvestmentMarket)
		setStr(g.ext(attrExperience), u.InvestmentExperience)
		setStr(g.ext(attrRisk), u.RiskAppetite)
		setStr(g.ext(attrGender), u.Gender)
		setStr(g.ext(attrAvatarID), u.AvatarID)
		if u.BirthYear != nil {
			if *u.BirthYear == 0 {
				patch[g.ext(attrBirthYear)] = nil
			} else {
				patch[g.ext(attrBirthYear)] = *u.BirthYear
			}
		}
		if u.EmailOptIn != nil {
			patch[g.ext(attrEmailOptIn)] = *u.EmailOptIn
		}
	}
	if len(patch) == 0 {
		return nil
	}

	body, _ := json.Marshal(patch)
	resp, err := g.do(ctx, http.MethodPatch, "/users/"+oid, bytes.NewReader(body), "application/json")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if err := graphError(resp); err != nil {
		return err
	}
	g.forget(oid)
	return nil
}

func (g *GraphDirectory) forget(oid string) {
	g.mu.Lock()
	delete(g.cache, oid)
	g.mu.Unlock()
}

// do gửi request tới Graph kèm token app-only.
func (g *GraphDirectory) do(ctx context.Context, method, path string, body io.Reader, contentType string) (*http.Response, error) {
	token, err := g.token(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, g.graphURL+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := g.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("không gọi được Microsoft Graph: %w", err)
	}
	return resp, nil
}

// graphError đổi response lỗi của Graph thành thông báo dễ hiểu (nil nếu thành công).
func graphError(resp *http.Response) error {
	if resp.StatusCode < 400 {
		return nil
	}
	var body struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body)
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("Microsoft Graph từ chối (HTTP %d %s): app registration thiếu quyền Application "+
			"User.ReadWrite.All / User.Read.All hoặc chưa bấm Grant admin consent", resp.StatusCode, body.Error.Code)
	}
	if body.Error.Message != "" {
		return fmt.Errorf("Microsoft Graph trả lỗi HTTP %d: %s", resp.StatusCode, body.Error.Message)
	}
	return fmt.Errorf("Microsoft Graph trả lỗi HTTP %d", resp.StatusCode)
}

// token lấy access token app-only, dùng lại tới khi còn 5 phút thì xin token mới.
func (g *GraphDirectory) token(ctx context.Context) (string, error) {
	g.mu.Lock()
	if g.accessToken != "" && g.now().Before(g.tokenExpiry.Add(-5*time.Minute)) {
		t := g.accessToken
		g.mu.Unlock()
		return t, nil
	}
	g.mu.Unlock()

	form := url.Values{
		"client_id":     {g.clientID},
		"client_secret": {g.clientSecret},
		"scope":         {"https://graph.microsoft.com/.default"},
		"grant_type":    {"client_credentials"},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := g.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("không lấy được token Microsoft Graph: %w", err)
	}
	defer resp.Body.Close()

	var body struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.AccessToken == "" {
		reason := body.Error
		if reason == "" {
			reason = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
		// vd invalid_client = sai / hết hạn ENTRA_GRAPH_CLIENT_SECRET
		return "", fmt.Errorf("không lấy được token Microsoft Graph (%s) - kiểm tra ENTRA_GRAPH_CLIENT_SECRET", reason)
	}

	g.mu.Lock()
	g.accessToken = body.AccessToken
	g.tokenExpiry = g.now().Add(time.Duration(body.ExpiresIn) * time.Second)
	g.mu.Unlock()
	return body.AccessToken, nil
}
