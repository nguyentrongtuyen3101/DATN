package infrastructure

import (
	"log"

	"github.com/robfig/cron/v3"
)

// NewCronScheduler tạo scheduler dùng chung cho các job Analytics (gộp nến...).
// cron.WithSeconds() cho phép cấu hình lịch chi tiết tới giây, khớp format "*/30 * * * * *" trong .env.
// SkipIfStillRunning: lượt trước chưa xong thì bỏ qua lượt mới, job không bao giờ chạy song song với chính nó.
func NewCronScheduler() *cron.Cron {
	c := cron.New(
		cron.WithSeconds(),
		cron.WithChain(cron.SkipIfStillRunning(cron.DefaultLogger)),
	)
	log.Println("✅ Cron scheduler đã khởi tạo")
	return c
}
