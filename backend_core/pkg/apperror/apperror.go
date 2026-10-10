package apperror

import "fmt"

// Code là mã lỗi chuẩn hoá, dùng chung cho mọi tầng delivery (HTTP, RabbitMQ...).
type Code string

const (
	CodeNotFound     Code = "NOT_FOUND"
	CodeInvalid      Code = "INVALID_INPUT"
	CodeConflict     Code = "CONFLICT"
	CodeUnauthorized Code = "UNAUTHORIZED"
	CodeForbidden    Code = "FORBIDDEN"
	CodeInternal     Code = "INTERNAL_ERROR"
)

// FieldError mô tả lỗi validate của 1 field cụ thể - dùng cho response "errors" dạng mảng.
type FieldError struct {
	Field   string
	Message string
}

// AppError là kiểu lỗi chuẩn cho toàn bộ usecase - thay thế fmt.Errorf thường.
type AppError struct {
	Code    Code
	Message string
	Fields  []FieldError // chỉ có giá trị khi là lỗi validate nhiều field, thường nil
	Err     error        // lỗi gốc bên dưới, giữ lại để log chi tiết, không lộ ra client
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Err
}

func NotFound(message string, err error) *AppError {
	return &AppError{Code: CodeNotFound, Message: message, Err: err}
}

// Invalid dùng cho lỗi input đơn giản, không cần chỉ rõ field nào.
func Invalid(message string, err error) *AppError {
	return &AppError{Code: CodeInvalid, Message: message, Err: err}
}

// Validation dùng khi cần chỉ rõ lỗi ở từng field cụ thể (vd form nhiều trường).
func Validation(message string, fields []FieldError) *AppError {
	return &AppError{Code: CodeInvalid, Message: message, Fields: fields}
}

func Conflict(message string, err error) *AppError {
	return &AppError{Code: CodeConflict, Message: message, Err: err}
}

func Unauthorized(message string, err error) *AppError {
	return &AppError{Code: CodeUnauthorized, Message: message, Err: err}
}

// Forbidden: đã đăng nhập nhưng không có role được phép.
func Forbidden(message string) *AppError {
	return &AppError{Code: CodeForbidden, Message: message}
}

func Internal(message string, err error) *AppError {
	return &AppError{Code: CodeInternal, Message: message, Err: err}
}
