package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

func oidN(i int) string { return fmt.Sprintf("00000000-0000-0000-0000-%012d", i) }

// fakeGraph: /token cấp token, /users trả người dùng theo $filter "id in (...)"; oid số lẻ dùng identities (email
// đăng nhập External ID), oid 99 không tồn tại.
func fakeGraph(t *testing.T, usersStatus int) (*httptest.Server, *atomic.Int32, *atomic.Int32) {
	var tokens, userCalls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			tokens.Add(1)
			json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 3600})
		case "/users":
			userCalls.Add(1)
			if r.Header.Get("Authorization") != "Bearer tok" {
				t.Errorf("thiếu token: %q", r.Header.Get("Authorization"))
			}
			if usersStatus != 0 {
				w.WriteHeader(usersStatus)
				return
			}
			filter := r.URL.Query().Get("$filter")
			inner := strings.TrimSuffix(strings.TrimPrefix(filter, "id in ("), ")")
			ids := strings.Split(inner, ",")
			if len(ids) > graphFilterChunk {
				t.Errorf("1 lần lọc %d oid, Graph chỉ cho tối đa %d", len(ids), graphFilterChunk)
			}
			var value []map[string]any
			for _, q := range ids {
				id := strings.Trim(q, "'")
				if id == oidN(99) {
					continue
				}
				u := map[string]any{"id": id, "displayName": "Người " + id[len(id)-2:]}
				if id[len(id)-1]%2 == 1 {
					u["identities"] = []map[string]string{{"signInType": "emailAddress", "issuerAssignedId": id[len(id)-2:] + "@mail.vn"}}
				} else {
					u["mail"] = id[len(id)-2:] + "@corp.vn"
				}
				value = append(value, u)
			}
			json.NewEncoder(w).Encode(map[string]any{"value": value})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &tokens, &userCalls
}

func newTestDirectory(srv *httptest.Server) *GraphDirectory {
	g := NewGraphDirectory("tenant", "client", "secret", "")
	g.tokenURL, g.graphURL = srv.URL+"/token", srv.URL
	return g
}

func TestGraphDirectory_LookupChunksCachesAndPicksEmail(t *testing.T) {
	srv, tokens, calls := fakeGraph(t, 0)
	g := newTestDirectory(srv)
	ctx := context.Background()

	oids := []string{"không-phải-guid'); DROP"}
	for i := 1; i <= 20; i++ {
		oids = append(oids, oidN(i))
	}
	oids = append(oids, oidN(99))

	got, err := g.Lookup(ctx, oids)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 20 {
		t.Fatalf("muốn 20 người (bỏ oid sai định dạng + oid không tồn tại), nhận %d", len(got))
	}
	if calls.Load() != 2 {
		t.Errorf("21 oid hợp lệ phải chia 2 lần gọi (15 + 6), gọi %d", calls.Load())
	}
	if u := got[oidN(1)]; u.DisplayName != "Người 01" || u.Email != "01@mail.vn" {
		t.Errorf("email đăng nhập External ID lấy từ identities, nhận %+v", u)
	}
	if u := got[oidN(2)]; u.Email != "02@corp.vn" {
		t.Errorf("có mail thì dùng mail, nhận %+v", u)
	}

	// Lần 2: lấy từ đệm (kể cả oid không tồn tại), không gọi Graph, không xin token mới
	if _, err := g.Lookup(ctx, oids); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 2 || tokens.Load() != 1 {
		t.Errorf("lần 2 phải dùng đệm: users calls=%d, tokens=%d", calls.Load(), tokens.Load())
	}
}

func TestGraphDirectory_MissingPermissionExplainsWhy(t *testing.T) {
	srv, _, _ := fakeGraph(t, http.StatusForbidden)
	_, err := newTestDirectory(srv).Lookup(context.Background(), []string{oidN(1)})
	if err == nil || !strings.Contains(err.Error(), "User.Read.All") {
		t.Errorf("thiếu quyền phải báo rõ cần User.Read.All, nhận %v", err)
	}
}

func TestGraphDirectory_ProfileReadAndUpdate(t *testing.T) {
	const ext = "extension_abc123_"
	oid := oidN(7)
	var lastPatch map[string]any
	var userCalls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/token":
			json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 3600})
		case r.URL.Path == "/users" && r.Method == http.MethodGet:
			userCalls.Add(1)
			if sel := r.URL.Query().Get("$select"); !strings.Contains(sel, ext+"BirthYear") || !strings.Contains(sel, "city") {
				t.Errorf("$select thiếu thuộc tính: %s", sel)
			}
			json.NewEncoder(w).Encode(map[string]any{"value": []map[string]any{{
				"id": oid, "displayName": "An", "city": "Hà Nội", "createdDateTime": "2026-10-10T08:00:00Z",
				"identities": []map[string]string{
					{"signInType": "emailAddress", "issuerAssignedId": "an@mail.vn"},
					{"signInType": "federated", "issuer": "google.com"},
				},
				ext + "InvestmentMarket": "crypto", ext + "BirthYear": 1999, ext + "EmailOptIn": false, ext + "AvatarId": "avatar-03",
			}}})
		case r.URL.Path == "/users/"+oid && r.Method == http.MethodPatch:
			json.NewDecoder(r.Body).Decode(&lastPatch)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	g := NewGraphDirectory("tenant", "client", "secret", "abc-123")
	g.tokenURL, g.graphURL = srv.URL+"/token", srv.URL
	ctx := context.Background()

	profiles, err := g.Profiles(ctx, []string{oid})
	if err != nil {
		t.Fatal(err)
	}
	p := profiles[oid]
	if p.DisplayName != "An" || p.Email != "an@mail.vn" || p.City != "Hà Nội" || p.InvestmentMarket != "crypto" ||
		p.BirthYear == nil || *p.BirthYear != 1999 || p.EmailOptIn == nil || *p.EmailOptIn || p.CreatedAt == nil ||
		strings.Join(p.SignInMethods, ",") != "email,google" || p.Gender != "" || p.AvatarID != "avatar-03" {
		t.Errorf("hồ sơ đọc sai: %+v", p)
	}

	name, empty, zero, yes := "An mới", "", 0, true
	if err := g.UpdateProfile(ctx, oid, domain.ProfileUpdate{DisplayName: &name, City: &empty, BirthYear: &zero, EmailOptIn: &yes}); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"displayName": "An mới", "city": nil, ext + "BirthYear": nil, ext + "EmailOptIn": true}
	if fmt.Sprint(lastPatch) != fmt.Sprint(want) {
		t.Errorf("PATCH = %v, muốn %v (chuỗi rỗng / năm 0 -> null, trường không sửa không gửi)", lastPatch, want)
	}
	g.Profiles(ctx, []string{oid})
	if userCalls.Load() != 2 {
		t.Errorf("sửa hồ sơ xong phải đọc lại từ Graph (xoá đệm), số lần đọc = %d", userCalls.Load())
	}
}

// Lọc "id in (...)" đúng 1 oid đã bị xoá trên Entra: Graph trả 404 thay vì danh sách rỗng
func TestGraphDirectory_SingleDeletedUserIsNotFoundNotError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			json.NewEncoder(w).Encode(map[string]any{"access_token": "tok", "expires_in": 3600})
			return
		}
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]any{"error": map[string]string{"code": "Request_ResourceNotFound"}})
	}))
	t.Cleanup(srv.Close)

	got, err := newTestDirectory(srv).Profiles(context.Background(), []string{oidN(5)})
	if err != nil || len(got) != 0 {
		t.Errorf("1 oid không tồn tại phải là rỗng, không lỗi; nhận %v, %v", got, err)
	}
}
