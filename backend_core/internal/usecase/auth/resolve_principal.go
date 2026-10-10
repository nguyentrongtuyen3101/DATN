package auth

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// ResolvePrincipalUsecase đổi oid trong token Entra thành Principal kèm role.
// Lần đầu đăng nhập thì tự tạo principal với role user (không cần webhook từ Entra).
type ResolvePrincipalUsecase struct {
	principalRepo domain.PrincipalRepository
	// bootstrapAdmins: oid được cấp role admin tự động (BOOTSTRAP_ADMIN_OIDS),
	// để có admin đầu tiên mà không phải chạy SQL tay.
	bootstrapAdmins map[string]bool
}

func NewResolvePrincipalUsecase(principalRepo domain.PrincipalRepository, bootstrapAdminOIDs []string) *ResolvePrincipalUsecase {
	admins := make(map[string]bool, len(bootstrapAdminOIDs))
	for _, oid := range bootstrapAdminOIDs {
		admins[oid] = true
	}
	return &ResolvePrincipalUsecase{principalRepo: principalRepo, bootstrapAdmins: admins}
}

func (uc *ResolvePrincipalUsecase) Handle(ctx context.Context, oid string) (*domain.Principal, error) {
	if oid == "" {
		return nil, apperror.Unauthorized("Token không có thông tin người dùng (oid)", nil)
	}

	principal, err := uc.principalRepo.FindByEntraOID(ctx, oid)
	if err != nil {
		return nil, apperror.Internal("Không đọc được thông tin người dùng", err)
	}

	if principal == nil {
		roles := []string{domain.RoleUser}
		if uc.bootstrapAdmins[oid] {
			roles = append(roles, domain.RoleAdmin)
		}
		principal, err = uc.principalRepo.CreateWithRoles(ctx, &domain.Principal{
			ID:       uuid.New().String(),
			EntraOID: oid,
			Roles:    roles,
		})
		if err != nil {
			return nil, apperror.Internal("Không tạo được người dùng mới", err)
		}
		return principal, nil
	}

	// Đã đăng nhập từ trước khi được thêm vào BOOTSTRAP_ADMIN_OIDS -> bổ sung role admin
	if uc.bootstrapAdmins[oid] && !principal.HasRole(domain.RoleAdmin) {
		if err := uc.principalRepo.AddRole(ctx, principal.ID, domain.RoleAdmin); err != nil {
			return nil, apperror.Internal(fmt.Sprintf("Không gán được role admin cho %s", oid), err)
		}
		principal.Roles = append(principal.Roles, domain.RoleAdmin)
	}
	return principal, nil
}
