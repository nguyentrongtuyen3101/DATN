// Package profile: hồ sơ cá nhân của người dùng đang đăng nhập - đọc / sửa trực tiếp trên Entra (Graph).
package profile

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

const (
	MaxDisplayNameLen = 64
	MinAge            = 13
	// Số avatar mặc định - phải khớp số file frontend/public/avatars/avatar-01.png .. avatar-NN.png
	AvatarCount = 30
)

// Avatars: mã avatar mặc định chọn được (avatar-01 .. avatar-NN).
var Avatars = func() []string {
	ids := make([]string, AvatarCount)
	for i := range ids {
		ids[i] = fmt.Sprintf("avatar-%02d", i+1)
	}
	return ids
}()

var (
	Markets     = []string{"stock", "crypto", "both"}
	Experiences = []string{"beginner", "intermediate", "expert"}
	Risks       = []string{"low", "medium", "high"}
	Genders     = []string{"male", "female", "other", "undisclosed"}
	// 34 đơn vị hành chính cấp tỉnh từ 1/7/2025 + "Nước ngoài". Chọn từ danh sách để thống kê không bị
	// lệch vì cách viết (HCM / TP.HCM / Sài Gòn).
	Provinces = []string{
		"Hà Nội", "Huế", "Hải Phòng", "Đà Nẵng", "TP. Hồ Chí Minh", "Cần Thơ",
		"Tuyên Quang", "Cao Bằng", "Lai Châu", "Lào Cai", "Thái Nguyên", "Điện Biên", "Lạng Sơn", "Sơn La",
		"Phú Thọ", "Bắc Ninh", "Quảng Ninh", "Hưng Yên", "Ninh Bình", "Thanh Hóa", "Nghệ An", "Hà Tĩnh",
		"Quảng Trị", "Quảng Ngãi", "Gia Lai", "Khánh Hòa", "Lâm Đồng", "Đắk Lắk", "Đồng Nai", "Tây Ninh",
		"Vĩnh Long", "Đồng Tháp", "Cà Mau", "An Giang",
		"Nước ngoài",
	}
)

type Usecase struct {
	directory domain.ProfileDirectory // nil = chưa cấu hình Microsoft Graph
	now       func() time.Time
}

func NewUsecase(directory domain.ProfileDirectory) *Usecase {
	return &Usecase{directory: directory, now: time.Now}
}

func (uc *Usecase) ready() error {
	if uc.directory == nil {
		return apperror.Conflict("Chưa cấu hình Microsoft Graph (ENTRA_GRAPH_CLIENT_SECRET) nên chưa xem / sửa được hồ sơ", nil)
	}
	return nil
}

func (uc *Usecase) Get(ctx context.Context, oid string) (*domain.UserProfile, error) {
	if err := uc.ready(); err != nil {
		return nil, err
	}
	profiles, err := uc.directory.Profiles(ctx, []string{oid})
	if err != nil {
		return nil, apperror.Internal("Không đọc được hồ sơ từ Entra: "+err.Error(), err)
	}
	p, ok := profiles[oid]
	if !ok {
		return nil, apperror.NotFound("Không tìm thấy tài khoản trên Entra", nil)
	}
	return &p, nil
}

// Update kiểm tra rồi ghi các trường được gửi lên Entra, trả về hồ sơ mới.
func (uc *Usecase) Update(ctx context.Context, oid string, in domain.ProfileUpdate) (*domain.UserProfile, error) {
	if err := uc.ready(); err != nil {
		return nil, err
	}
	in, fieldErrs := uc.normalize(in)
	if len(fieldErrs) > 0 {
		return nil, apperror.Validation("Thông tin hồ sơ không hợp lệ", fieldErrs)
	}
	if err := uc.directory.UpdateProfile(ctx, oid, in); err != nil {
		return nil, apperror.Internal("Không lưu được hồ sơ lên Entra: "+err.Error(), err)
	}
	return uc.Get(ctx, oid)
}

func (uc *Usecase) normalize(in domain.ProfileUpdate) (domain.ProfileUpdate, []apperror.FieldError) {
	var errs []apperror.FieldError
	add := func(field, msg string) { errs = append(errs, apperror.FieldError{Field: field, Message: msg}) }

	if in.DisplayName != nil {
		name := strings.Join(strings.Fields(*in.DisplayName), " ")
		in.DisplayName = &name
		if name == "" {
			add("displayName", "Tên hiển thị không được để trống")
		} else if utf8.RuneCountInString(name) > MaxDisplayNameLen {
			add("displayName", fmt.Sprintf("Tên hiển thị tối đa %d ký tự", MaxDisplayNameLen))
		}
	}
	// Chuỗi rỗng = xoá giá trị (không bắt buộc điền), khác rỗng phải thuộc danh sách
	oneOf := func(field string, v *string, allowed []string) {
		if v != nil && *v != "" && !slices.Contains(allowed, *v) {
			add(field, "Giá trị phải là một trong: "+strings.Join(allowed, ", "))
		}
	}
	oneOf("city", in.City, Provinces)
	oneOf("investmentMarket", in.InvestmentMarket, Markets)
	oneOf("investmentExperience", in.InvestmentExperience, Experiences)
	oneOf("riskAppetite", in.RiskAppetite, Risks)
	oneOf("gender", in.Gender, Genders)
	oneOf("avatarId", in.AvatarID, Avatars)

	if in.BirthYear != nil && *in.BirthYear != 0 {
		maxYear := uc.now().Year() - MinAge
		if *in.BirthYear < 1900 || *in.BirthYear > maxYear {
			add("birthYear", fmt.Sprintf("Năm sinh phải từ 1900 tới %d", maxYear))
		}
	}
	return in, errs
}
