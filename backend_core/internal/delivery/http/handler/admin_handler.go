package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/middleware"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/admin"
)

// AdminHandler: API nhóm /api/v1/admin (chỉ role admin).
type AdminHandler struct {
	users  *admin.UsersUsecase
	system *admin.SystemUsecase
	stats  *admin.StatsUsecase
	ml     *admin.MLMonitorUsecase
}

func NewAdminHandler(users *admin.UsersUsecase, system *admin.SystemUsecase, stats *admin.StatsUsecase, ml *admin.MLMonitorUsecase) *AdminHandler {
	return &AdminHandler{users: users, system: system, stats: stats, ml: ml}
}

type UserResponse struct {
	ID             string   `json:"id"`
	EntraOID       string   `json:"entraOid"`
	DisplayName    string   `json:"displayName"` // từ Entra (Graph), rỗng nếu không tra được
	Email          string   `json:"email"`
	AvatarID       string   `json:"avatarId"`
	Roles          []string `json:"roles"`
	WatchlistItems int      `json:"watchlistItems"`
}

func toUserResponse(u domain.UserSummary) UserResponse {
	return UserResponse{
		ID: u.ID, EntraOID: u.EntraOID, DisplayName: u.DisplayName, Email: u.Email, AvatarID: u.AvatarID,
		Roles: u.Roles, WatchlistItems: u.WatchlistItems,
	}
}

type UserListResponse struct {
	Users []UserResponse `json:"users"`
	// Tên / email lấy từ Microsoft Graph: chưa cấu hình (configured = false) hoặc lỗi (error) thì chỉ có oid
	DirectoryConfigured bool   `json:"directoryConfigured"`
	DirectoryError      string `json:"directoryError,omitempty"`
}

// ListUsers - GET /api/v1/admin/users
func (h *AdminHandler) ListUsers(c *gin.Context) {
	list, err := h.users.List(c.Request.Context())
	if err != nil {
		response.HandleError(c, err)
		return
	}
	data := UserListResponse{
		Users:               make([]UserResponse, 0, len(list.Users)),
		DirectoryConfigured: list.DirectoryConfigured,
		DirectoryError:      list.DirectoryError,
	}
	for _, u := range list.Users {
		data.Users = append(data.Users, toUserResponse(u))
	}
	response.Success(c, http.StatusOK, "", data)
}

// GrantRole - PUT /api/v1/admin/users/:id/roles/:role
func (h *AdminHandler) GrantRole(c *gin.Context) {
	user, err := h.users.GrantRole(c.Request.Context(), c.Param("id"), c.Param("role"))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "", toUserResponse(*user))
}

// RevokeRole - DELETE /api/v1/admin/users/:id/roles/:role
func (h *AdminHandler) RevokeRole(c *gin.Context) {
	actor, _ := middleware.PrincipalFrom(c)
	user, err := h.users.RevokeRole(c.Request.Context(), actor, c.Param("id"), c.Param("role"))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "", toUserResponse(*user))
}

type SymbolCountResponse struct {
	AssetType string `json:"assetType"`
	Active    int    `json:"active"`
	Tracked   int    `json:"tracked"`
}

type DataStatsResponse struct {
	Symbols          []SymbolCountResponse `json:"symbols"`
	TicksLastMinute  int64                 `json:"ticksLastMinute"`
	LatestTickAt     *time.Time            `json:"latestTickAt"`
	PredictionsLastH int64                 `json:"predictionsLastHour"`
	DatabaseBytes    int64                 `json:"databaseBytes"`
}

type QueueStatusResponse struct {
	Name      string `json:"name"`
	Messages  int    `json:"messages"`
	Consumers int    `json:"consumers"`
	Error     string `json:"error,omitempty"`
}

type ServiceStatusResponse struct {
	Name      string         `json:"name"`
	URL       string         `json:"url"`
	Up        bool           `json:"up"`
	LatencyMs int64          `json:"latencyMs"`
	Detail    map[string]any `json:"detail,omitempty"`
	Error     string         `json:"error,omitempty"`
}

type SystemStatusResponse struct {
	CheckedAt   time.Time               `json:"checkedAt"`
	StartedAt   time.Time               `json:"startedAt"`
	LiveClients int                     `json:"liveClients"`
	LiveTickers int                     `json:"liveTickers"`
	Data        *DataStatsResponse      `json:"data"`
	DataError   string                  `json:"dataError,omitempty"`
	Queues      []QueueStatusResponse   `json:"queues"`
	Services    []ServiceStatusResponse `json:"services"`
}

// SystemStatus - GET /api/v1/admin/system
func (h *AdminHandler) SystemStatus(c *gin.Context) {
	s := h.system.Status(c.Request.Context())
	out := SystemStatusResponse{
		CheckedAt: s.CheckedAt, StartedAt: s.StartedAt, LiveClients: s.LiveClients, LiveTickers: s.LiveTickers,
		DataError: s.DataError, Queues: make([]QueueStatusResponse, 0, len(s.Queues)),
		Services: make([]ServiceStatusResponse, 0, len(s.Services)),
	}
	if s.Data != nil {
		d := &DataStatsResponse{
			TicksLastMinute: s.Data.TicksLastMinute, LatestTickAt: s.Data.LatestTickAt,
			PredictionsLastH: s.Data.PredictionsLastH, DatabaseBytes: s.Data.DatabaseBytes,
			Symbols: make([]SymbolCountResponse, 0, len(s.Data.Symbols)),
		}
		for _, c := range s.Data.Symbols {
			d.Symbols = append(d.Symbols, SymbolCountResponse{AssetType: c.AssetType, Active: c.Active, Tracked: c.Tracked})
		}
		out.Data = d
	}
	for _, q := range s.Queues {
		out.Queues = append(out.Queues, QueueStatusResponse{Name: q.Name, Messages: q.Messages, Consumers: q.Consumers, Error: q.Error})
	}
	for _, sv := range s.Services {
		out.Services = append(out.Services, ServiceStatusResponse{
			Name: sv.Name, URL: sv.URL, Up: sv.Up, LatencyMs: sv.LatencyMs, Detail: sv.Detail, Error: sv.Error,
		})
	}
	response.Success(c, http.StatusOK, "", out)
}

type BucketResponse struct {
	Key   string `json:"key"` // "unknown" = chưa điền
	Count int    `json:"count"`
}

type UserStatsResponse struct {
	TotalUsers          int              `json:"totalUsers"`
	ProfilesFound       int              `json:"profilesFound"`
	DirectoryConfigured bool             `json:"directoryConfigured"`
	DirectoryError      string           `json:"directoryError,omitempty"`
	Gender              []BucketResponse `json:"gender"`
	AgeGroups           []BucketResponse `json:"ageGroups"`
	Cities              []BucketResponse `json:"cities"`
	Markets             []BucketResponse `json:"markets"`
	Experiences         []BucketResponse `json:"experiences"`
	Risks               []BucketResponse `json:"risks"`
	EmailOptIn          int              `json:"emailOptIn"`
}

func toBuckets(bs []admin.Bucket) []BucketResponse {
	out := make([]BucketResponse, len(bs))
	for i, b := range bs {
		out[i] = BucketResponse{Key: b.Key, Count: b.Count}
	}
	return out
}

// UserStats - GET /api/v1/admin/user-stats
func (h *AdminHandler) UserStats(c *gin.Context) {
	s, err := h.stats.UserStats(c.Request.Context())
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "", UserStatsResponse{
		TotalUsers: s.TotalUsers, ProfilesFound: s.ProfilesFound, DirectoryConfigured: s.DirectoryConfigured,
		DirectoryError: s.DirectoryError, Gender: toBuckets(s.Gender), AgeGroups: toBuckets(s.AgeGroups),
		Cities: toBuckets(s.Cities), Markets: toBuckets(s.Markets), Experiences: toBuckets(s.Experiences),
		Risks: toBuckets(s.Risks), EmailOptIn: s.EmailOptIn,
	})
}
