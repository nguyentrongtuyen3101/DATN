package admin

import (
	"context"
	"sort"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/internal/usecase/profile"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// Unknown: nhóm "chưa điền" trong mọi phân bố.
const Unknown = "unknown"

// Bucket: 1 nhóm trong phân bố (vd giới tính "female": 12 người).
type Bucket struct {
	Key   string
	Count int
}

// UserStats: phân bố người dùng theo các thông tin hồ sơ (đọc từ Entra), cho biểu đồ ở trang quản trị.
type UserStats struct {
	TotalUsers          int
	ProfilesFound       int // số người tra được hồ sơ trên Entra
	DirectoryConfigured bool
	DirectoryError      string
	Gender              []Bucket
	AgeGroups           []Bucket
	Cities              []Bucket // nhiều -> ít, "chưa điền" ở cuối
	Markets             []Bucket
	Experiences         []Bucket
	Risks               []Bucket
	EmailOptIn          int
}

var ageGroups = []struct {
	key      string
	min, max int // tuổi [min, max]
}{
	{"under18", 0, 17}, {"18-24", 18, 24}, {"25-34", 25, 34}, {"35-44", 35, 44}, {"45-54", 45, 54}, {"55+", 55, 200},
}

type StatsUsecase struct {
	repo      domain.PrincipalAdminRepository
	directory domain.ProfileDirectory
	now       func() time.Time
}

func NewStatsUsecase(repo domain.PrincipalAdminRepository, directory domain.ProfileDirectory) *StatsUsecase {
	return &StatsUsecase{repo: repo, directory: directory, now: time.Now}
}

func (uc *StatsUsecase) UserStats(ctx context.Context) (UserStats, error) {
	users, err := uc.repo.ListUsers(ctx)
	if err != nil {
		return UserStats{}, apperror.Internal("Không đọc được danh sách người dùng", err)
	}
	out := UserStats{TotalUsers: len(users), DirectoryConfigured: uc.directory != nil}

	profiles := map[string]domain.UserProfile{}
	if uc.directory != nil && len(users) > 0 {
		oids := make([]string, len(users))
		for i, u := range users {
			oids[i] = u.EntraOID
		}
		if profiles, err = uc.directory.Profiles(ctx, oids); err != nil {
			out.DirectoryError = err.Error()
		}
	}
	out.ProfilesFound = len(profiles)

	count := func(order []string) (map[string]int, func() []Bucket) {
		m := map[string]int{}
		return m, func() []Bucket {
			b := make([]Bucket, 0, len(order)+1)
			for _, k := range order {
				b = append(b, Bucket{k, m[k]})
			}
			return append(b, Bucket{Unknown, m[Unknown]})
		}
	}
	gender, genderBuckets := count(profile.Genders)
	market, marketBuckets := count(profile.Markets)
	exp, expBuckets := count(profile.Experiences)
	risk, riskBuckets := count(profile.Risks)
	ageKeys := make([]string, len(ageGroups))
	for i, g := range ageGroups {
		ageKeys[i] = g.key
	}
	age, ageBuckets := count(ageKeys)
	cities := map[string]int{}

	key := func(v string) string {
		if v == "" {
			return Unknown
		}
		return v
	}
	year := uc.now().Year()
	for _, u := range users {
		p := profiles[u.EntraOID] // không tra được hồ sơ -> mọi trường rỗng -> "chưa điền"
		gender[key(p.Gender)]++
		market[key(p.InvestmentMarket)]++
		exp[key(p.InvestmentExperience)]++
		risk[key(p.RiskAppetite)]++
		cities[key(p.City)]++
		if p.EmailOptIn != nil && *p.EmailOptIn {
			out.EmailOptIn++
		}
		group := Unknown
		if p.BirthYear != nil {
			a := year - *p.BirthYear
			for _, g := range ageGroups {
				if a >= g.min && a <= g.max {
					group = g.key
				}
			}
		}
		age[group]++
	}

	out.Gender, out.Markets, out.Experiences, out.Risks, out.AgeGroups =
		genderBuckets(), marketBuckets(), expBuckets(), riskBuckets(), ageBuckets()
	for city, n := range cities {
		if city != Unknown {
			out.Cities = append(out.Cities, Bucket{city, n})
		}
	}
	sort.Slice(out.Cities, func(i, j int) bool {
		if out.Cities[i].Count != out.Cities[j].Count {
			return out.Cities[i].Count > out.Cities[j].Count
		}
		return out.Cities[i].Key < out.Cities[j].Key
	})
	out.Cities = append(out.Cities, Bucket{Unknown, cities[Unknown]})
	return out, nil
}
