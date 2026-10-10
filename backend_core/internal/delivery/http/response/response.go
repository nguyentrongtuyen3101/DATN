package response

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/pkg/apperror"
)

// Envelope là cấu trúc chuẩn cho MỌI response HTTP - thành công lẫn lỗi.
type Envelope struct {
	Success   bool         `json:"success"`
	Message   string       `json:"message"`
	Data      interface{}  `json:"data"`
	Errors    []ErrorField `json:"errors"`
	Timestamp string       `json:"timestamp"`
}

// ErrorField khớp đúng shape { field, message } theo yêu cầu.
type ErrorField struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

var codeToStatus = map[apperror.Code]int{
	apperror.CodeNotFound:     http.StatusNotFound,
	apperror.CodeInvalid:      http.StatusBadRequest,
	apperror.CodeConflict:     http.StatusConflict,
	apperror.CodeUnauthorized: http.StatusUnauthorized,
	apperror.CodeForbidden:    http.StatusForbidden,
	apperror.CodeInternal:     http.StatusInternalServerError,
}

func now() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// Success trả về response thành công đúng format chuẩn.
// message có thể để "" -> tự động dùng "Success".
func Success(c *gin.Context, statusCode int, message string, data interface{}) {
	if message == "" {
		message = "Success"
	}
	c.JSON(statusCode, Envelope{
		Success:   true,
		Message:   message,
		Data:      data,
		Errors:    nil,
		Timestamp: now(),
	})
}

// Fail trả về response lỗi thủ công, có thể kèm danh sách lỗi field (hoặc nil nếu không cần).
func Fail(c *gin.Context, statusCode int, message string, errs []ErrorField) {
	c.JSON(statusCode, Envelope{
		Success:   false,
		Message:   message,
		Data:      nil,
		Errors:    errs,
		Timestamp: now(),
	})
}

// HandleError là hàm DUY NHẤT mọi handler nên gọi khi usecase trả về lỗi.
// Tự động nhận diện AppError (kể cả lỗi validate nhiều field), map đúng HTTP status,
// không cần viết lặp lại logic map lỗi ở từng handler riêng lẻ.
func HandleError(c *gin.Context, err error) {
	var appErr *apperror.AppError

	if errors.As(err, &appErr) {
		status, ok := codeToStatus[appErr.Code]
		if !ok {
			status = http.StatusInternalServerError
		}

		log.Printf("❌ [%s] %v", appErr.Code, err)

		var errFields []ErrorField
		for _, f := range appErr.Fields {
			errFields = append(errFields, ErrorField{Field: f.Field, Message: f.Message})
		}

		Fail(c, status, appErr.Message, errFields)
		return
	}

	// Lỗi lạ không phải AppError (bug chưa lường trước) - luôn trả 500, không lộ chi tiết kỹ thuật
	log.Printf("❌ [UNEXPECTED] %v", err)
	Fail(c, http.StatusInternalServerError, "Đã có lỗi xảy ra, vui lòng thử lại sau", nil)
}
