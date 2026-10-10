package postgres

import (
	"context"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// Integration test - cách chạy xem candle_repo_test.go.
func TestPrincipalRepository(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("bỏ qua integration test: chưa đặt TEST_DATABASE_URL")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("không kết nối được DB test: %v", err)
	}
	repo := NewPrincipalRepository(pool)

	oid := uuid.NewString()
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, "DELETE FROM principals WHERE entra_oid = $1", oid); err != nil {
			t.Errorf("dọn principal lỗi: %v", err)
		}
		pool.Close()
	})

	if p, err := repo.FindByEntraOID(ctx, oid); err != nil || p != nil {
		t.Fatalf("oid chưa đăng ký: muốn (nil, nil), nhận (%v, %v)", p, err)
	}

	// 10 request đầu tiên của cùng 1 người tới cùng lúc: chỉ được tạo đúng 1 principal, role không bị trùng
	var wg sync.WaitGroup
	results := make([]*domain.Principal, 10)
	errs := make([]error, 10)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], errs[i] = repo.CreateWithRoles(ctx, &domain.Principal{
				ID: uuid.NewString(), EntraOID: oid, Roles: []string{domain.RoleUser},
			})
		}(i)
	}
	wg.Wait()

	for i := range results {
		if errs[i] != nil {
			t.Fatalf("request %d lỗi: %v", i, errs[i])
		}
		if results[i].ID != results[0].ID {
			t.Fatalf("tạo ra nhiều principal cho cùng oid: %s và %s", results[0].ID, results[i].ID)
		}
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM principals WHERE entra_oid = $1", oid).Scan(&count); err != nil || count != 1 {
		t.Fatalf("số principal = %d (err %v), muốn 1", count, err)
	}
	if !slices.Equal(results[0].Roles, []string{domain.RoleUser}) {
		t.Fatalf("role = %v, muốn [user]", results[0].Roles)
	}

	// Gán admin, gán lại lần 2 không lỗi, role không tồn tại thì lỗi
	id := results[0].ID
	if err := repo.AddRole(ctx, id, domain.RoleAdmin); err != nil {
		t.Fatalf("AddRole admin lỗi: %v", err)
	}
	if err := repo.AddRole(ctx, id, domain.RoleAdmin); err != nil {
		t.Fatalf("AddRole admin lần 2 phải không lỗi: %v", err)
	}
	if err := repo.AddRole(ctx, id, "superman"); err == nil {
		t.Fatal("AddRole role không tồn tại phải lỗi")
	}

	p, err := repo.FindByEntraOID(ctx, oid)
	if err != nil || !slices.Equal(p.Roles, []string{domain.RoleAdmin, domain.RoleUser}) {
		t.Fatalf("sau khi gán admin: role = %v (err %v), muốn [admin user]", p.Roles, err)
	}

	// Role chưa có trong bảng roles -> tạo principal phải lỗi, không tạo nửa vời
	badOID := uuid.NewString()
	if _, err := repo.CreateWithRoles(ctx, &domain.Principal{ID: uuid.NewString(), EntraOID: badOID, Roles: []string{"superman"}}); err == nil {
		t.Fatal("tạo principal với role không tồn tại phải lỗi")
	}
	if p, _ := repo.FindByEntraOID(ctx, badOID); p != nil {
		t.Fatal("tạo lỗi nhưng principal vẫn được ghi vào DB (transaction không rollback)")
	}
}
