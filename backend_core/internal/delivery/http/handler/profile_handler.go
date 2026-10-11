package handler

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/middleware"
	"github.com/nguyentrongtuyen3101/backend_core/internal/delivery/http/response"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/profile"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// ProfileHandler: hồ sơ của người dùng đang đăng nhập (lưu trên Entra, không lưu DB). Ảnh đại diện lấy từ
// Gravatar ở frontend (Entra External ID không lưu được ảnh).
type ProfileHandler struct {
	uc *profile.Usecase
}

func NewProfileHandler(uc *profile.Usecase) *ProfileHandler {
	return &ProfileHandler{uc: uc}
}

type ProfileResponse struct {
	DisplayName          string     `json:"displayName"`
	Email                string     `json:"email"`
	SignInMethods        []string   `json:"signInMethods"`
	CreatedAt            *time.Time `json:"createdAt"`
	City                 string     `json:"city"`
	InvestmentMarket     string     `json:"investmentMarket"`
	InvestmentExperience string     `json:"investmentExperience"`
	RiskAppetite         string     `json:"riskAppetite"`
	Gender               string     `json:"gender"`
	BirthYear            *int       `json:"birthYear"`
	EmailOptIn           *bool      `json:"emailOptIn"`
	AvatarID             string     `json:"avatarId"` // '' = chưa chọn
	// Giá trị hợp lệ của các ô chọn - frontend dựng form theo đây, không giữ bản sao danh sách
	Options ProfileOptions `json:"options"`
}

type ProfileOptions struct {
	Markets     []string `json:"markets"`
	Experiences []string `json:"experiences"`
	Risks       []string `json:"risks"`
	Genders     []string `json:"genders"`
	Provinces   []string `json:"provinces"`
	Avatars     []string `json:"avatars"` // ảnh tương ứng: /avatars/<mã>.png
}

// UpdateProfileRequest: trường bỏ trống (không gửi) = giữ nguyên; "" / birthYear 0 = xoá giá trị.
type UpdateProfileRequest struct {
	DisplayName          *string `json:"displayName"`
	City                 *string `json:"city"`
	InvestmentMarket     *string `json:"investmentMarket"`
	InvestmentExperience *string `json:"investmentExperience"`
	RiskAppetite         *string `json:"riskAppetite"`
	Gender               *string `json:"gender"`
	BirthYear            *int    `json:"birthYear"`
	EmailOptIn           *bool   `json:"emailOptIn"`
	AvatarID             *string `json:"avatarId"`
}

func toProfileResponse(p *domain.UserProfile) ProfileResponse {
	methods := p.SignInMethods
	if methods == nil {
		methods = []string{}
	}
	return ProfileResponse{
		DisplayName: p.DisplayName, Email: p.Email, SignInMethods: methods, CreatedAt: p.CreatedAt, City: p.City,
		InvestmentMarket: p.InvestmentMarket, InvestmentExperience: p.InvestmentExperience,
		RiskAppetite: p.RiskAppetite, Gender: p.Gender, BirthYear: p.BirthYear, EmailOptIn: p.EmailOptIn,
		AvatarID: p.AvatarID,
		Options: ProfileOptions{
			Markets: profile.Markets, Experiences: profile.Experiences, Risks: profile.Risks,
			Genders: profile.Genders, Provinces: profile.Provinces, Avatars: profile.Avatars,
		},
	}
}

func currentOID(c *gin.Context) (string, bool) {
	principal, ok := middleware.PrincipalFrom(c)
	if !ok {
		response.HandleError(c, apperror.Unauthorized("Cần đăng nhập", nil))
		return "", false
	}
	return principal.EntraOID, true
}

// Get - GET /api/v1/me/profile
func (h *ProfileHandler) Get(c *gin.Context) {
	oid, ok := currentOID(c)
	if !ok {
		return
	}
	p, err := h.uc.Get(c.Request.Context(), oid)
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "", toProfileResponse(p))
}

// Update - PATCH /api/v1/me/profile
func (h *ProfileHandler) Update(c *gin.Context) {
	oid, ok := currentOID(c)
	if !ok {
		return
	}
	var req UpdateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.HandleError(c, apperror.Invalid("Dữ liệu gửi lên không phải JSON hợp lệ", err))
		return
	}
	p, err := h.uc.Update(c.Request.Context(), oid, domain.ProfileUpdate(req))
	if err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, http.StatusOK, "", toProfileResponse(p))
}
