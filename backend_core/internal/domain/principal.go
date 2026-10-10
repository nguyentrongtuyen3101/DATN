package domain

import "context"

// Tên role, khớp với dữ liệu seed trong bảng roles.
// Guest không phải role: là request không gửi token, nên không có Principal.
const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

// TokenIdentity là thông tin người dùng lấy từ access token đã được kiểm tra chữ ký.
type TokenIdentity struct {
	OID  string // claim "oid": id cố định của người dùng trong tenant
	Name string // claim "name": tên hiển thị trên Entra, có thể rỗng
}

// Principal là người dùng đã đăng nhập qua Entra External ID ít nhất 1 lần.
type Principal struct {
	ID       string
	EntraOID string // claim "oid" trong token Entra
	Roles    []string
}

func (p *Principal) HasRole(role string) bool {
	for _, r := range p.Roles {
		if r == role {
			return true
		}
	}
	return false
}

type PrincipalRepository interface {
	// FindByEntraOID trả về (nil, nil) nếu chưa có principal nào với oid này.
	FindByEntraOID(ctx context.Context, oid string) (*Principal, error)
	// CreateWithRoles tạo principal kèm role ban đầu. Nếu oid đã tồn tại (2 request đầu tiên
	// tới cùng lúc) thì không tạo thêm, trả về principal hiện có.
	CreateWithRoles(ctx context.Context, p *Principal) (*Principal, error)
	AddRole(ctx context.Context, principalID, role string) error
}
