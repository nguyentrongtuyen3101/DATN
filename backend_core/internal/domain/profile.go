package domain

import (
	"context"
	"time"
)

// UserProfile: hồ sơ người dùng lưu trên Entra (Microsoft Graph) - hệ thống không lưu bản sao trong DB.
// Chuỗi rỗng / nil = người dùng chưa điền.
type UserProfile struct {
	DisplayName   string
	Email         string
	SignInMethods []string // "email" (email + mật khẩu), "google", hoặc tên nhà cung cấp khác
	CreatedAt     *time.Time
	City          string // tỉnh / thành (thuộc tính city có sẵn của Entra)

	// Thuộc tính tự tạo (custom user attributes của External ID)
	InvestmentMarket     string // stock | crypto | both
	InvestmentExperience string // beginner | intermediate | expert
	RiskAppetite         string // low | medium | high
	Gender               string // male | female | other | undisclosed
	BirthYear            *int
	EmailOptIn           *bool
	AvatarID             string // avatar mặc định đã chọn (vd avatar-07), ảnh nằm ở frontend/public/avatars
}

// ProfileUpdate: trường nil = giữ nguyên; chuỗi rỗng / BirthYear = 0 = xoá giá trị.
type ProfileUpdate struct {
	DisplayName          *string
	City                 *string
	InvestmentMarket     *string
	InvestmentExperience *string
	RiskAppetite         *string
	Gender               *string
	BirthYear            *int
	EmailOptIn           *bool
	AvatarID             *string
}

// ProfileDirectory đọc / sửa hồ sơ trên Entra. Ảnh đại diện không lưu được trên tenant External ID (Graph cần
// Exchange) -> frontend lấy ảnh từ Gravatar theo email.
type ProfileDirectory interface {
	// Profiles: hồ sơ theo oid (oid không có trên Entra thì không có trong map)
	Profiles(ctx context.Context, oids []string) (map[string]UserProfile, error)
	UpdateProfile(ctx context.Context, oid string, update ProfileUpdate) error
}
