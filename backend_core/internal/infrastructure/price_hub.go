package infrastructure

import (
	"sync"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// subscriberBuffer: số tick xếp hàng tối đa cho 1 client. Client chậm (mạng yếu) đầy hàng đợi thì tick
// mới của nó bị bỏ - tick sau mang giá mới hơn nên không mất gì quan trọng, và không làm nghẽn việc
// nhận / lưu giá của cả hệ thống.
const subscriberBuffer = 64

type subscriber struct {
	ch      chan domain.PriceTick
	tickers []string
}

// PriceHub phát giá realtime trong bộ nhớ: price consumer Publish, mỗi kết nối SSE Subscribe các mã đang xem.
// Chỉ phục vụ client nối vào chính instance này (đủ cho 1 instance backend; chạy nhiều instance thì cần
// phát qua RabbitMQ / Redis pub-sub).
type PriceHub struct {
	mu     sync.RWMutex
	subs   map[string]map[*subscriber]struct{} // ticker -> các client đang nghe
	closed bool

	latestMu sync.Mutex
	latest   map[string]time.Time // ticker -> RecordedAt của tick mới nhất đã phát
}

func NewPriceHub() *PriceHub {
	return &PriceHub{subs: make(map[string]map[*subscriber]struct{}), latest: make(map[string]time.Time)}
}

// Stats: số client SSE đang kết nối và số mã đang có người nghe (trang trạng thái hệ thống).
func (h *PriceHub) Stats() (clients, tickers int) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	seen := make(map[*subscriber]struct{})
	for _, subs := range h.subs {
		for s := range subs {
			seen[s] = struct{}{}
		}
	}
	return len(seen), len(h.subs)
}

// Subscribe nhận tick của các mã; gọi hàm trả về để huỷ. Kênh bị đóng khi huỷ hoặc khi hub đóng.
func (h *PriceHub) Subscribe(tickers []string) (<-chan domain.PriceTick, func()) {
	s := &subscriber{ch: make(chan domain.PriceTick, subscriberBuffer), tickers: tickers}

	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		close(s.ch)
		return s.ch, func() {}
	}
	for _, t := range tickers {
		if h.subs[t] == nil {
			h.subs[t] = make(map[*subscriber]struct{})
		}
		h.subs[t][s] = struct{}{}
	}
	h.mu.Unlock()

	var once sync.Once
	return s.ch, func() { once.Do(func() { h.remove(s) }) }
}

func (h *PriceHub) remove(s *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return // Close đã đóng kênh
	}
	for _, t := range s.tickers {
		delete(h.subs[t], s)
		if len(h.subs[t]) == 0 {
			delete(h.subs, t)
		}
	}
	close(s.ch)
}

// Publish implement domain.PriceBroadcaster - không bao giờ chặn người gọi.
// Tick cũ hơn tick đã phát của cùng mã (nến lấy bù sau khi collector mất kết nối) chỉ được lưu DB, không phát:
// người đang xem giá hiện tại không bị nhảy về giá cũ.
func (h *PriceHub) Publish(tick domain.PriceTick) {
	h.latestMu.Lock()
	if last, ok := h.latest[tick.Ticker]; ok && tick.RecordedAt.Before(last) {
		h.latestMu.Unlock()
		return
	}
	h.latest[tick.Ticker] = tick.RecordedAt
	h.latestMu.Unlock()

	h.mu.RLock()
	defer h.mu.RUnlock()
	for s := range h.subs[tick.Ticker] {
		select {
		case s.ch <- tick:
		default: // client chậm, bỏ tick này
		}
	}
}

// Close đóng mọi kênh để các kết nối SSE kết thúc - gọi khi tắt server, nếu không http.Server.Shutdown
// phải chờ hết timeout vì kết nối SSE không bao giờ tự đóng.
func (h *PriceHub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	h.closed = true
	closed := make(map[*subscriber]struct{})
	for _, set := range h.subs {
		for s := range set {
			if _, done := closed[s]; !done {
				close(s.ch)
				closed[s] = struct{}{}
			}
		}
	}
	h.subs = nil
}
