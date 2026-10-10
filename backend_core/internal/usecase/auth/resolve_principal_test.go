package auth

import (
	"context"
	"slices"
	"testing"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// memoryRepo là PrincipalRepository trong bộ nhớ cho unit test.
type memoryRepo struct {
	byOID   map[string]*domain.Principal
	creates int
}

func newMemoryRepo() *memoryRepo { return &memoryRepo{byOID: map[string]*domain.Principal{}} }

func (m *memoryRepo) FindByEntraOID(_ context.Context, oid string) (*domain.Principal, error) {
	p, ok := m.byOID[oid]
	if !ok {
		return nil, nil
	}
	cp := *p
	cp.Roles = slices.Clone(p.Roles)
	return &cp, nil
}

func (m *memoryRepo) CreateWithRoles(ctx context.Context, p *domain.Principal) (*domain.Principal, error) {
	m.creates++
	m.byOID[p.EntraOID] = p
	return m.FindByEntraOID(ctx, p.EntraOID)
}

func (m *memoryRepo) AddRole(_ context.Context, principalID, role string) error {
	for _, p := range m.byOID {
		if p.ID == principalID && !p.HasRole(role) {
			p.Roles = append(p.Roles, role)
		}
	}
	return nil
}

func TestResolvePrincipal(t *testing.T) {
	ctx := context.Background()
	repo := newMemoryRepo()
	uc := NewResolvePrincipalUsecase(repo, []string{"boss"})

	// Lần đầu đăng nhập: tự tạo với role user
	p, err := uc.Handle(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(p.Roles, []string{domain.RoleUser}) {
		t.Errorf("user mới có role %v, muốn [user]", p.Roles)
	}

	// Lần sau: dùng lại, không tạo thêm
	p2, _ := uc.Handle(ctx, "u1")
	if p2.ID != p.ID || repo.creates != 1 {
		t.Errorf("đăng nhập lần 2 tạo principal mới (creates=%d)", repo.creates)
	}

	// oid trong BOOTSTRAP_ADMIN_OIDS: tạo kèm admin
	boss, _ := uc.Handle(ctx, "boss")
	if !boss.HasRole(domain.RoleAdmin) || !boss.HasRole(domain.RoleUser) {
		t.Errorf("bootstrap admin có role %v, muốn [user admin]", boss.Roles)
	}

	// Đã đăng nhập từ trước khi được thêm vào BOOTSTRAP_ADMIN_OIDS: lần sau được bổ sung admin
	uc2 := NewResolvePrincipalUsecase(repo, []string{"u1"})
	p3, _ := uc2.Handle(ctx, "u1")
	if !p3.HasRole(domain.RoleAdmin) {
		t.Errorf("u1 sau khi vào BOOTSTRAP_ADMIN_OIDS có role %v, muốn có admin", p3.Roles)
	}

	if _, err := uc.Handle(ctx, ""); err == nil {
		t.Error("oid rỗng phải lỗi")
	}
}
