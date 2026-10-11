// Package admin: chức năng quản trị - người dùng / role và trạng thái hệ thống.
package admin

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// ---------- Người dùng / role ----------

type UsersUsecase struct {
	repo      domain.PrincipalAdminRepository
	directory domain.UserDirectory // nil = chưa cấu hình Microsoft Graph -> không có tên / email
}

func NewUsersUsecase(repo domain.PrincipalAdminRepository, directory domain.UserDirectory) *UsersUsecase {
	return &UsersUsecase{repo: repo, directory: directory}
}

// UserList: danh sách người dùng + trạng thái tra tên / email trên Entra (Graph lỗi vẫn trả danh sách).
type UserList struct {
	Users               []domain.UserSummary
	DirectoryConfigured bool
	DirectoryError      string
}

func (uc *UsersUsecase) List(ctx context.Context) (UserList, error) {
	users, err := uc.repo.ListUsers(ctx)
	if err != nil {
		return UserList{}, apperror.Internal("Không đọc được danh sách người dùng", err)
	}
	out := UserList{Users: users, DirectoryConfigured: uc.directory != nil}
	if err := uc.enrich(ctx, out.Users); err != nil {
		out.DirectoryError = err.Error()
	}
	return out, nil
}

// enrich điền tên / email từ Entra vào danh sách (sửa tại chỗ). Không cấu hình Graph thì bỏ qua.
func (uc *UsersUsecase) enrich(ctx context.Context, users []domain.UserSummary) error {
	if uc.directory == nil || len(users) == 0 {
		return nil
	}
	oids := make([]string, len(users))
	for i, u := range users {
		oids[i] = u.EntraOID
	}
	found, err := uc.directory.Lookup(ctx, oids)
	for i := range users {
		if d, ok := found[users[i].EntraOID]; ok {
			users[i].DisplayName, users[i].Email, users[i].AvatarID = d.DisplayName, d.Email, d.AvatarID
		}
	}
	return err
}

func (uc *UsersUsecase) GrantRole(ctx context.Context, targetID, role string) (*domain.UserSummary, error) {
	if err := validateRole(role); err != nil {
		return nil, err
	}
	if _, err := uc.find(ctx, targetID); err != nil {
		return nil, err
	}
	if err := uc.repo.AddRole(ctx, targetID, role); err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không cấp được role %s", role), err)
	}
	return uc.find(ctx, targetID)
}

// RevokeRole thu role. Admin không được tự thu quyền admin của chính mình (tránh hệ thống không còn ai quản trị).
// Lưu ý: tài khoản trong BOOTSTRAP_ADMIN_OIDS được cấp lại admin ở lần đăng nhập sau.
func (uc *UsersUsecase) RevokeRole(ctx context.Context, actor *domain.Principal, targetID, role string) (*domain.UserSummary, error) {
	if err := validateRole(role); err != nil {
		return nil, err
	}
	if actor != nil && actor.ID == targetID && role == domain.RoleAdmin {
		return nil, apperror.Conflict("Không thể tự thu quyền admin của chính mình", nil)
	}
	if _, err := uc.find(ctx, targetID); err != nil {
		return nil, err
	}
	if err := uc.repo.RemoveRole(ctx, targetID, role); err != nil {
		return nil, apperror.Internal(fmt.Sprintf("Không thu được role %s", role), err)
	}
	return uc.find(ctx, targetID)
}

func (uc *UsersUsecase) find(ctx context.Context, id string) (*domain.UserSummary, error) {
	u, err := uc.repo.FindUser(ctx, id)
	if errors.Is(err, domain.ErrNotFound) {
		return nil, apperror.NotFound("Không tìm thấy người dùng", err)
	}
	if err != nil {
		return nil, apperror.Internal("Không đọc được người dùng", err)
	}
	one := []domain.UserSummary{*u}
	_ = uc.enrich(ctx, one) // thiếu tên không làm hỏng thao tác cấp / thu role (thường đã có trong đệm)
	return &one[0], nil
}

func validateRole(role string) error {
	if role != domain.RoleUser && role != domain.RoleAdmin {
		return apperror.Validation("Tham số không hợp lệ", []apperror.FieldError{
			{Field: "role", Message: "Chỉ có role user hoặc admin"},
		})
	}
	return nil
}

// ---------- Trạng thái hệ thống ----------

type QueueInspector interface {
	QueueStats(names []string) []domain.QueueStatus
}

type ServiceProbe interface {
	Probe(ctx context.Context) domain.ServiceStatus
}

type HubStats interface {
	Stats() (clients, tickers int)
}

// SystemStatus là ảnh chụp trạng thái toàn hệ thống. Từng phần lỗi thì ghi lỗi vào phần đó, không làm hỏng cả trang.
type SystemStatus struct {
	CheckedAt   time.Time
	StartedAt   time.Time
	LiveClients int
	LiveTickers int
	Data        *domain.DataStats
	DataError   string
	Queues      []domain.QueueStatus
	Services    []domain.ServiceStatus
}

type SystemUsecase struct {
	stats      domain.SystemStatsRepository
	queues     QueueInspector
	queueNames []string
	probes     []ServiceProbe
	hub        HubStats
	startedAt  time.Time
}

func NewSystemUsecase(
	stats domain.SystemStatsRepository, queues QueueInspector, queueNames []string, probes []ServiceProbe, hub HubStats,
) *SystemUsecase {
	return &SystemUsecase{stats: stats, queues: queues, queueNames: queueNames, probes: probes, hub: hub, startedAt: time.Now()}
}

// Status hỏi DB, RabbitMQ và các service song song (mỗi service tối đa vài giây).
func (uc *SystemUsecase) Status(ctx context.Context) SystemStatus {
	out := SystemStatus{CheckedAt: time.Now(), StartedAt: uc.startedAt, Services: make([]domain.ServiceStatus, len(uc.probes))}
	out.LiveClients, out.LiveTickers = uc.hub.Stats()

	var wg sync.WaitGroup
	wg.Add(2 + len(uc.probes))
	go func() {
		defer wg.Done()
		if data, err := uc.stats.DataStats(ctx); err != nil {
			out.DataError = err.Error()
		} else {
			out.Data = &data
		}
	}()
	go func() {
		defer wg.Done()
		if uc.queues != nil {
			out.Queues = uc.queues.QueueStats(uc.queueNames)
		}
	}()
	for i, p := range uc.probes {
		go func(i int, p ServiceProbe) {
			defer wg.Done()
			out.Services[i] = p.Probe(ctx)
		}(i, p)
	}
	wg.Wait()
	return out
}
