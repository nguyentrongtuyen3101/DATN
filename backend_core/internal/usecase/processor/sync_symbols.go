package processor

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// minSnapshotRatio: danh sách "đầy đủ" ít hơn tỉ lệ này so với số mã đang hoạt động thì coi là dữ liệu nguồn
// bất thường (SSI từng trả thiếu: endpoint Securities chỉ trả vài mã) -> vẫn upsert nhưng KHÔNG ngừng mã nào,
// tránh 1 lần lỗi nguồn tắt gần hết danh mục.
const minSnapshotRatio = 0.5

// SymbolItem là 1 mã trong lô đồng bộ - tầng delivery tự map DTO sang đây.
type SymbolItem struct {
	Ticker    string
	Name      string
	AssetType string
	Exchange  string
	Tracked   bool // Data_Collector đang lấy giá mã này
	// VolumeRank: hạng khối lượng 24h, nil = nguồn không gửi (giữ hạng cũ); hạng < 1 bị bỏ
	VolumeRank *int32
}

// SyncSymbolsInput là 1 lô đồng bộ danh mục mã từ Data_Collector.
type SyncSymbolsInput struct {
	Source string
	// Complete = true: Items là danh sách ĐẦY ĐỦ hiện tại của AssetType -> mã cùng loại không có trong lô
	// đã huỷ niêm yết / bỏ theo dõi và bị đánh dấu ngừng. False: chỉ thêm / cập nhật.
	Complete  bool
	AssetType string
	Items     []SymbolItem
}

type SyncSymbolsUsecase struct {
	symbolRepo domain.SymbolRepository
}

func NewSyncSymbolsUsecase(symbolRepo domain.SymbolRepository) *SyncSymbolsUsecase {
	return &SyncSymbolsUsecase{symbolRepo: symbolRepo}
}

func (uc *SyncSymbolsUsecase) Handle(ctx context.Context, input SyncSymbolsInput) (domain.SymbolSyncResult, error) {
	if input.Complete && !domain.IsValidAssetType(input.AssetType) {
		return domain.SymbolSyncResult{}, apperror.Invalid(
			fmt.Sprintf("Danh sách đầy đủ phải ghi rõ assetType hợp lệ, nhận được %q", input.AssetType), nil)
	}

	symbols, skipped := normalizeItems(input)
	if skipped > 0 {
		log.Printf("⚠️ Bỏ qua %d mã không hợp lệ trong lô đồng bộ %s/%s", skipped, input.Source, input.AssetType)
	}
	if len(symbols) == 0 {
		return domain.SymbolSyncResult{}, nil
	}

	deactivate := ""
	if input.Complete {
		active, err := uc.symbolRepo.CountActive(ctx, input.AssetType)
		if err != nil {
			return domain.SymbolSyncResult{}, apperror.Internal("Không đếm được mã đang hoạt động", err)
		}
		if float64(len(symbols)) >= float64(active)*minSnapshotRatio {
			deactivate = input.AssetType
		} else {
			log.Printf("⚠️ Danh sách %s/%s chỉ có %d mã so với %d mã đang hoạt động - nghi dữ liệu nguồn thiếu, không ngừng mã nào",
				input.Source, input.AssetType, len(symbols), active)
		}
	}

	result, err := uc.symbolRepo.SyncBatch(ctx, symbols, deactivate)
	if err != nil {
		return result, apperror.Internal(fmt.Sprintf("Không đồng bộ được %d mã", len(symbols)), err)
	}
	return result, nil
}

// normalizeItems làm sạch lô: bỏ mã rỗng / loại tài sản sai (hoặc lệch loại của danh sách đầy đủ),
// gộp mã trùng (giữ bản sau cùng - 1 câu upsert không được đụng cùng 1 dòng 2 lần).
func normalizeItems(input SyncSymbolsInput) (symbols []domain.Symbol, skipped int) {
	index := make(map[string]int, len(input.Items))
	for _, item := range input.Items {
		ticker := strings.TrimSpace(item.Ticker) // giữ nguyên hoa / thường: mã chỉ số SSI phân biệt (HNXIndex)
		valid := ticker != "" && len([]rune(ticker)) <= maxTickerLen && domain.IsValidAssetType(item.AssetType) &&
			(!input.Complete || item.AssetType == input.AssetType)
		if !valid {
			skipped++
			continue
		}

		s := domain.Symbol{
			Ticker:    ticker,
			Name:      normalizeName(item.Name, ticker),
			AssetType: item.AssetType,
			Exchange:  strings.TrimSpace(item.Exchange),
			IsActive:  true,
			IsTracked: item.Tracked,
		}
		if item.VolumeRank != nil && *item.VolumeRank >= 1 {
			s.VolumeRank = item.VolumeRank
		}
		if i, seen := index[ticker]; seen {
			symbols[i] = s
			continue
		}
		index[ticker] = len(symbols)
		symbols = append(symbols, s)
	}
	return symbols, skipped
}

// Khớp độ dài cột symbols.ticker VARCHAR(20) / symbols.name VARCHAR(100).
const (
	maxTickerLen = 20
	maxNameLen   = 100
)

// normalizeName dùng ticker khi thiếu tên, gộp khoảng trắng (kể cả khoảng trắng không ngắt dòng mà SSI
// hay chèn vào tên chỉ số), cắt theo rune để không cắt giữa ký tự UTF-8 tiếng Việt.
func normalizeName(name, ticker string) string {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return ticker
	}
	if runes := []rune(name); len(runes) > maxNameLen {
		return string(runes[:maxNameLen])
	}
	return name
}
