package domain

import "context"

// MaxWatchlistItems: số mã yêu thích tối đa / người dùng. Trang chủ mở 1 luồng giá realtime cho mọi thẻ
// (4 chỉ số + 10 cổ phiếu nổi bật + 10 coin + mã yêu thích), luồng nhận tối đa 50 mã.
const MaxWatchlistItems = 25

type WatchlistRepository interface {
	// List: mã yêu thích theo thứ tự thêm vào (cũ -> mới)
	List(ctx context.Context, principalID string) ([]Symbol, error)
	// Add không lỗi nếu mã đã có trong danh sách
	Add(ctx context.Context, principalID, symbolID string) error
	// Remove không lỗi nếu mã không có trong danh sách
	Remove(ctx context.Context, principalID, symbolID string) error
}
