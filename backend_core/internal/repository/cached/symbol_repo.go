// Package cached bọc repository bằng bộ nhớ đệm trong RAM cho các truy vấn lặp lại nhiều.
package cached

import (
	"context"
	"sync"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

type symbolEntry struct {
	symbol  domain.Symbol
	expires time.Time
}

// SymbolRepository đệm FindByTicker: mỗi tick giá đều tra mã (vài trăm lần / giây giờ cao điểm khi streaming
// SSI đẩy giá ~1.800 cổ phiếu) -> bỏ được 1 truy vấn DB / tick. Chỉ backend ghi bảng symbols (qua SyncBatch) nên
// xoá đệm sau mỗi lần đồng bộ là đủ; TTL chỉ để phòng sửa DB bằng tay. Mã không tồn tại không được đệm.
type SymbolRepository struct {
	domain.SymbolRepository // các method khác gọi thẳng repository gốc

	ttl     time.Duration
	now     func() time.Time
	mu      sync.RWMutex
	entries map[string]symbolEntry
}

func NewSymbolRepository(inner domain.SymbolRepository, ttl time.Duration) *SymbolRepository {
	return &SymbolRepository{SymbolRepository: inner, ttl: ttl, now: time.Now, entries: make(map[string]symbolEntry)}
}

func (r *SymbolRepository) FindByTicker(ctx context.Context, ticker string) (*domain.Symbol, error) {
	r.mu.RLock()
	e, ok := r.entries[ticker]
	r.mu.RUnlock()
	if ok && r.now().Before(e.expires) {
		s := e.symbol // trả bản sao: nơi gọi sửa struct không làm hỏng đệm
		return &s, nil
	}

	s, err := r.SymbolRepository.FindByTicker(ctx, ticker)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.entries[ticker] = symbolEntry{symbol: *s, expires: r.now().Add(r.ttl)}
	r.mu.Unlock()
	return s, nil
}

// SyncBatch đồng bộ rồi xoá toàn bộ đệm (mã có thể vừa bị ngừng / đổi cờ tracked).
func (r *SymbolRepository) SyncBatch(ctx context.Context, symbols []domain.Symbol, deactivateAssetType string) (domain.SymbolSyncResult, error) {
	res, err := r.SymbolRepository.SyncBatch(ctx, symbols, deactivateAssetType)
	if err == nil {
		r.Invalidate()
	}
	return res, err
}

func (r *SymbolRepository) Invalidate() {
	r.mu.Lock()
	r.entries = make(map[string]symbolEntry)
	r.mu.Unlock()
}
