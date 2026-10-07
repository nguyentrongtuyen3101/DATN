package infrastructure

import (
	"log"

	"github.com/robfig/cron/v3"
)

// NewCronScheduler tạo scheduler dùng chung cho các job Analytics (gộp nến, tính indicator...).
// cron.WithSeconds() cho phép cấu hình lịch chi tiết tới giây, khớp format "*/30 * * * * *" trong .env.
func NewCronScheduler() *cron.Cron {
	c := cron.New(cron.WithSeconds())
	log.Println("✅ Cron scheduler đã khởi tạo")
	return c
}
