package admin

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

type memoryUsers struct {
	users map[string]*domain.UserSummary
}

func (m *memoryUsers) ListUsers(context.Context) ([]domain.UserSummary, error) {
	var out []domain.UserSummary
	for _, u := range m.users {
		out = append(out, *u)
	}
	return out, nil
}
func (m *memoryUsers) FindUser(_ context.Context, id string) (*domain.UserSummary, error) {
	u, ok := m.users[id]
	if !ok {
		return nil, domain.ErrNotFound
	}
	c := *u
	return &c, nil
}
func (m *memoryUsers) AddRole(_ context.Context, id, role string) error {
	if !slices.Contains(m.users[id].Roles, role) {
		m.users[id].Roles = append(m.users[id].Roles, role)
	}
	return nil
}
func (m *memoryUsers) RemoveRole(_ context.Context, id, role string) error {
	m.users[id].Roles = slices.DeleteFunc(m.users[id].Roles, func(r string) bool { return r == role })
	return nil
}

func codeOf(err error) apperror.Code {
	var appErr *apperror.AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	return ""
}

func TestUsers_GrantRevokeAndGuards(t *testing.T) {
	ctx := context.Background()
	repo := &memoryUsers{users: map[string]*domain.UserSummary{
		"me":    {ID: "me", Roles: []string{"admin", "user"}},
		"other": {ID: "other", Roles: []string{"user"}},
	}}
	uc := NewUsersUsecase(repo, nil)
	me := &domain.Principal{ID: "me", Roles: []string{"admin", "user"}}

	u, err := uc.GrantRole(ctx, "other", "admin")
	if err != nil || !slices.Contains(u.Roles, "admin") {
		t.Fatalf("cấp admin: %+v, %v", u, err)
	}
	if u, err = uc.RevokeRole(ctx, me, "other", "admin"); err != nil || slices.Contains(u.Roles, "admin") {
		t.Fatalf("thu admin của người khác: %+v, %v", u, err)
	}
	if _, err := uc.RevokeRole(ctx, me, "me", "admin"); codeOf(err) != apperror.CodeConflict {
		t.Errorf("tự thu quyền admin phải bị chặn, nhận %v", err)
	}
	if _, err := uc.GrantRole(ctx, "other", "superuser"); codeOf(err) != apperror.CodeInvalid {
		t.Errorf("role lạ phải báo lỗi tham số, nhận %v", err)
	}
	if _, err := uc.GrantRole(ctx, "ghost", "user"); codeOf(err) != apperror.CodeNotFound {
		t.Errorf("người dùng không tồn tại phải NotFound, nhận %v", err)
	}
}

type fakeStats struct{ err error }

func (f fakeStats) DataStats(context.Context) (domain.DataStats, error) {
	return domain.DataStats{TicksLastMinute: 42}, f.err
}

type fakeQueues struct{}

func (fakeQueues) QueueStats(names []string) []domain.QueueStatus {
	out := make([]domain.QueueStatus, len(names))
	for i, n := range names {
		out[i] = domain.QueueStatus{Name: n, Messages: i}
	}
	return out
}

type fakeProbe struct{ name string }

func (p fakeProbe) Probe(context.Context) domain.ServiceStatus {
	return domain.ServiceStatus{Name: p.name, Up: p.name == "up"}
}

type fakeHub struct{}

func (fakeHub) Stats() (int, int) { return 3, 12 }

func TestSystemStatus_CollectsEveryPart(t *testing.T) {
	uc := NewSystemUsecase(fakeStats{}, fakeQueues{}, []string{"a", "b"}, []ServiceProbe{fakeProbe{"up"}, fakeProbe{"down"}}, fakeHub{})
	s := uc.Status(context.Background())
	if s.Data == nil || s.Data.TicksLastMinute != 42 || len(s.Queues) != 2 || s.LiveClients != 3 || s.LiveTickers != 12 {
		t.Errorf("thiếu phần trạng thái: %+v", s)
	}
	if len(s.Services) != 2 || s.Services[0].Name != "up" || !s.Services[0].Up || s.Services[1].Up {
		t.Errorf("service phải giữ đúng thứ tự cấu hình: %+v", s.Services)
	}

	broken := NewSystemUsecase(fakeStats{err: errors.New("db down")}, fakeQueues{}, nil, nil, fakeHub{})
	if s := broken.Status(context.Background()); s.Data != nil || s.DataError == "" {
		t.Errorf("DB lỗi phải ghi DataError, không làm hỏng cả trang: %+v", s)
	}
}

type fakeDirectory struct{ err error }

func (f fakeDirectory) Lookup(_ context.Context, oids []string) (map[string]domain.DirectoryUser, error) {
	out := map[string]domain.DirectoryUser{}
	for _, oid := range oids {
		if oid == "oid-a" {
			out[oid] = domain.DirectoryUser{DisplayName: "An", Email: "an@mail.vn"}
		}
	}
	return out, f.err
}

func TestUsers_ListEnrichesFromDirectory(t *testing.T) {
	ctx := context.Background()
	repo := &memoryUsers{users: map[string]*domain.UserSummary{
		"a": {ID: "a", EntraOID: "oid-a", Roles: []string{"user"}},
		"b": {ID: "b", EntraOID: "oid-b", Roles: []string{"user"}},
	}}

	list, err := NewUsersUsecase(repo, fakeDirectory{}).List(ctx)
	if err != nil || !list.DirectoryConfigured || list.DirectoryError != "" {
		t.Fatalf("List: %+v, %v", list, err)
	}
	for _, u := range list.Users {
		if u.ID == "a" && (u.DisplayName != "An" || u.Email != "an@mail.vn") {
			t.Errorf("a phải có tên + email từ Entra, nhận %+v", u)
		}
		if u.ID == "b" && u.DisplayName != "" {
			t.Errorf("b không có trên Entra thì để trống, nhận %+v", u)
		}
	}

	// Graph lỗi: vẫn trả danh sách, kèm lý do
	list, err = NewUsersUsecase(repo, fakeDirectory{err: errors.New("thiếu quyền")}).List(ctx)
	if err != nil || len(list.Users) != 2 || list.DirectoryError != "thiếu quyền" {
		t.Errorf("Graph lỗi phải vẫn có danh sách + DirectoryError: %+v, %v", list, err)
	}

	// Chưa cấu hình Graph
	if list, _ = NewUsersUsecase(repo, nil).List(ctx); list.DirectoryConfigured {
		t.Error("không có directory thì DirectoryConfigured = false")
	}
}
