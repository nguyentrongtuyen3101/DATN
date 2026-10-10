package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type principalRepository struct {
	pool *pgxpool.Pool
}

// NewPrincipalRepository trả về implementation của domain.PrincipalRepository dùng Postgres.
func NewPrincipalRepository(pool *pgxpool.Pool) domain.PrincipalRepository {
	return &principalRepository{pool: pool}
}

func (r *principalRepository) FindByEntraOID(ctx context.Context, oid string) (*domain.Principal, error) {
	query := `
		SELECT p.id, p.entra_oid, COALESCE(array_agg(r.name ORDER BY r.name) FILTER (WHERE r.name IS NOT NULL), '{}')
		FROM principals p
		LEFT JOIN principal_roles pr ON pr.principal_id = p.id
		LEFT JOIN roles r ON r.id = pr.role_id
		WHERE p.entra_oid = $1
		GROUP BY p.id, p.entra_oid`

	var p domain.Principal
	err := r.pool.QueryRow(ctx, query, oid).Scan(&p.ID, &p.EntraOID, &p.Roles)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("lỗi query principal %s: %w", oid, err)
	}
	return &p, nil
}

func (r *principalRepository) CreateWithRoles(ctx context.Context, p *domain.Principal) (*domain.Principal, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("lỗi mở transaction tạo principal: %w", err)
	}
	defer tx.Rollback(ctx) // không làm gì nếu đã Commit

	// ON CONFLICT DO NOTHING + RETURNING: request thua trong cuộc đua không nhận được dòng nào
	// -> không gán role lần 2, chỉ đọc lại principal đã được request kia tạo.
	var id string
	err = tx.QueryRow(ctx, `
		INSERT INTO principals (id, entra_oid) VALUES ($1, $2)
		ON CONFLICT (entra_oid) DO NOTHING
		RETURNING id`, p.ID, p.EntraOID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		if err := tx.Rollback(ctx); err != nil {
			return nil, fmt.Errorf("lỗi rollback tạo principal: %w", err)
		}
		return r.FindByEntraOID(ctx, p.EntraOID)
	}
	if err != nil {
		return nil, fmt.Errorf("lỗi insert principal %s: %w", p.EntraOID, err)
	}

	tag, err := tx.Exec(ctx, `
		INSERT INTO principal_roles (principal_id, role_id)
		SELECT $1, id FROM roles WHERE name = ANY($2)`, id, p.Roles)
	if err != nil {
		return nil, fmt.Errorf("lỗi gán role cho principal %s: %w", p.EntraOID, err)
	}
	if int(tag.RowsAffected()) != len(p.Roles) {
		return nil, fmt.Errorf("role %v không tồn tại đủ trong bảng roles (đã chạy migration chưa?)", p.Roles)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("lỗi commit tạo principal: %w", err)
	}
	return r.FindByEntraOID(ctx, p.EntraOID)
}

func (r *principalRepository) AddRole(ctx context.Context, principalID, role string) error {
	tag, err := r.pool.Exec(ctx, `
		INSERT INTO principal_roles (principal_id, role_id)
		SELECT $1, id FROM roles WHERE name = $2
		ON CONFLICT DO NOTHING`, principalID, role)
	if err != nil {
		return fmt.Errorf("lỗi gán role %s cho principal %s: %w", role, principalID, err)
	}
	if tag.RowsAffected() == 0 {
		// Không phân biệt được "đã có role" và "role không tồn tại" qua RowsAffected -> kiểm tra role
		var exists bool
		if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM roles WHERE name = $1)`, role).Scan(&exists); err != nil {
			return fmt.Errorf("lỗi kiểm tra role %s: %w", role, err)
		}
		if !exists {
			return fmt.Errorf("role %s không tồn tại", role)
		}
	}
	return nil
}
