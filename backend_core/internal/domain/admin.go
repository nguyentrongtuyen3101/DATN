package domain

import (
	"context"
	"time"
)

// UserSummary là 1 người dùng trong trang quản trị. DB chỉ lưu id + oid; tên / email lấy từ Entra (Graph).
type UserSummary struct {
	ID             string
	EntraOID       string
	DisplayName    string // từ Graph, rỗng nếu chưa cấu hình / không tra được
	Email          string
	AvatarID       string
	Roles          []string
	WatchlistItems int
}

// PrincipalAdminRepository: thao tác quản trị người dùng (tách khỏi PrincipalRepository dùng khi đăng nhập).
type PrincipalAdminRepository interface {
	ListUsers(ctx context.Context) ([]UserSummary, error)
	// FindUser trả về ErrNotFound nếu không có
	FindUser(ctx context.Context, principalID string) (*UserSummary, error)
	AddRole(ctx context.Context, principalID, role string) error
	RemoveRole(ctx context.Context, principalID, role string) error
}

// SymbolCount: số mã đang hoạt động / đang lấy giá của 1 loại tài sản.
type SymbolCount struct {
	AssetType string
	Active    int
	Tracked   int
}

// DataStats: số liệu dữ liệu trong DB cho trang trạng thái hệ thống.
type DataStats struct {
	Symbols          []SymbolCount
	TicksLastMinute  int64
	LatestTickAt     *time.Time
	PredictionsLastH int64
	DatabaseBytes    int64
}

type SystemStatsRepository interface {
	DataStats(ctx context.Context) (DataStats, error)
}

// QueueStatus: số message đang chờ + số consumer của 1 queue RabbitMQ.
type QueueStatus struct {
	Name      string
	Messages  int
	Consumers int
	Error     string // queue chưa được khai báo / không hỏi được
}

// ServiceStatus: kết quả gọi /health của 1 service khác (Data_Collector, ML service).
type ServiceStatus struct {
	Name      string
	URL       string
	Up        bool
	LatencyMs int64
	Detail    map[string]any // nội dung /health của service đó
	Error     string
}

// DirectoryUser: thông tin người dùng lấy trực tiếp từ thư mục Entra (Microsoft Graph), không lưu trong DB.
type DirectoryUser struct {
	DisplayName string
	Email       string
	AvatarID    string
}

// UserDirectory tra thông tin người dùng theo oid trên Entra. oid không tìm thấy thì không có trong map.
type UserDirectory interface {
	Lookup(ctx context.Context, oids []string) (map[string]DirectoryUser, error)
}
