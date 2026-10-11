package profile

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

type fakeDirectory struct {
	profile domain.UserProfile
	updated *domain.ProfileUpdate
}

func (f *fakeDirectory) Profiles(_ context.Context, oids []string) (map[string]domain.UserProfile, error) {
	return map[string]domain.UserProfile{oids[0]: f.profile}, nil
}
func (f *fakeDirectory) UpdateProfile(_ context.Context, _ string, u domain.ProfileUpdate) error {
	f.updated = &u
	if u.DisplayName != nil {
		f.profile.DisplayName = *u.DisplayName
	}
	return nil
}

func ptr[T any](v T) *T { return &v }

func fields(err error) map[string]bool {
	var appErr *apperror.AppError
	out := map[string]bool{}
	if errors.As(err, &appErr) {
		for _, f := range appErr.Fields {
			out[f.Field] = true
		}
	}
	return out
}

func TestProfile_UpdateValidatesAndNormalizes(t *testing.T) {
	dir := &fakeDirectory{}
	uc := NewUsecase(dir)
	uc.now = func() time.Time { return time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC) }
	ctx := context.Background()

	p, err := uc.Update(ctx, "oid", domain.ProfileUpdate{
		DisplayName: ptr("  Nguyễn   Văn  A "), City: ptr("Hà Nội"), InvestmentMarket: ptr("crypto"),
		Gender: ptr(""), BirthYear: ptr(1999),
	})
	if err != nil || p.DisplayName != "Nguyễn Văn A" {
		t.Fatalf("cập nhật hợp lệ: %+v, %v", p, err)
	}
	if dir.updated.Gender == nil || *dir.updated.Gender != "" {
		t.Error("chuỗi rỗng phải được giữ để xoá giá trị trên Entra")
	}

	_, err = uc.Update(ctx, "oid", domain.ProfileUpdate{
		DisplayName: ptr("   "), City: ptr("HCM"), RiskAppetite: ptr("rất cao"), BirthYear: ptr(2020),
		AvatarID: ptr("avatar-99"),
	})
	got := fields(err)
	for _, f := range []string{"displayName", "city", "riskAppetite", "birthYear", "avatarId"} {
		if !got[f] {
			t.Errorf("thiếu lỗi cho trường %s: %v", f, err)
		}
	}
	if _, err := uc.Update(ctx, "oid", domain.ProfileUpdate{AvatarID: ptr("avatar-30")}); err != nil {
		t.Errorf("avatar-30 hợp lệ (có %d avatar): %v", AvatarCount, err)
	}
	if _, err := uc.Update(ctx, "oid", domain.ProfileUpdate{BirthYear: ptr(0)}); err != nil {
		t.Errorf("năm sinh 0 = xoá giá trị, không phải lỗi: %v", err)
	}
}

func TestProfile_NotConfigured(t *testing.T) {
	var appErr *apperror.AppError
	if _, err := NewUsecase(nil).Get(context.Background(), "oid"); !errors.As(err, &appErr) || appErr.Code != apperror.CodeConflict {
		t.Errorf("chưa cấu hình Graph phải báo rõ, nhận %v", err)
	}
}
