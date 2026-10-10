package domain

import "errors"

// ErrNotFound: repository bọc lỗi này (fmt.Errorf("...: %w", ErrNotFound)) khi không có bản ghi, để usecase
// phân biệt "không có" (404 / tick vào DLQ) với lỗi DB (500 / requeue thử lại).
var ErrNotFound = errors.New("không tìm thấy")
