package admin

import (
	"context"
	"testing"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type profileDir struct{ profiles map[string]domain.UserProfile }

func (p profileDir) Profiles(context.Context, []string) (map[string]domain.UserProfile, error) {
	return p.profiles, nil
}
func (profileDir) UpdateProfile(context.Context, string, domain.ProfileUpdate) error { return nil }

func bucket(bs []Bucket, key string) int {
	for _, b := range bs {
		if b.Key == key {
			return b.Count
		}
	}
	return -1
}

func TestUserStats(t *testing.T) {
	y := func(v int) *int { return &v }
	yes := true
	repo := &memoryUsers{users: map[string]*domain.UserSummary{
		"a": {ID: "a", EntraOID: "oa"}, "b": {ID: "b", EntraOID: "ob"}, "c": {ID: "c", EntraOID: "oc"},
		"d": {ID: "d", EntraOID: "od"}, // không có trên Entra
	}}
	dir := profileDir{profiles: map[string]domain.UserProfile{
		"oa": {Gender: "female", BirthYear: y(2000), City: "Hà Nội", InvestmentMarket: "crypto", EmailOptIn: &yes},
		"ob": {Gender: "male", BirthYear: y(1980), City: "Hà Nội"},
		"oc": {City: "Đà Nẵng", BirthYear: y(2012)},
	}}
	uc := NewStatsUsecase(repo, dir)
	uc.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }

	s, err := uc.UserStats(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if s.TotalUsers != 4 || s.ProfilesFound != 3 || s.EmailOptIn != 1 {
		t.Errorf("tổng: %+v", s)
	}
	if bucket(s.Gender, "female") != 1 || bucket(s.Gender, "male") != 1 || bucket(s.Gender, Unknown) != 2 {
		t.Errorf("giới tính: %+v", s.Gender)
	}
	// 2026 - 2000 = 26 -> 25-34; 46 -> 45-54; 14 -> under18; d không có -> unknown
	if bucket(s.AgeGroups, "25-34") != 1 || bucket(s.AgeGroups, "45-54") != 1 || bucket(s.AgeGroups, "under18") != 1 || bucket(s.AgeGroups, Unknown) != 1 {
		t.Errorf("nhóm tuổi: %+v", s.AgeGroups)
	}
	if len(s.Cities) != 3 || s.Cities[0] != (Bucket{"Hà Nội", 2}) || s.Cities[2] != (Bucket{Unknown, 1}) {
		t.Errorf("tỉnh/thành phải xếp nhiều -> ít, chưa điền ở cuối: %+v", s.Cities)
	}
	if bucket(s.Markets, "crypto") != 1 || bucket(s.Markets, Unknown) != 3 {
		t.Errorf("thị trường: %+v", s.Markets)
	}
}
