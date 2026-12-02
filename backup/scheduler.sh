#!/bin/sh
# Lịch sao lưu: mỗi ngày lúc BACKUP_TIME (giờ VN, mặc định 03:30 - sau job train 02:00 và dọn dữ liệu 03:00).
# Vòng lặp ngủ tới giờ hẹn thay cho cron: image postgres không có sẵn cron, và log in thẳng ra docker logs.
set -u

TIME="${BACKUP_TIME:-03:30}"
echo "📅 Lịch sao lưu: mỗi ngày lúc $TIME, giữ ${BACKUP_KEEP:-7} bản gần nhất trong thư mục backups/"

while true; do
  now=$(date +%s)
  next=$(date -d "today $TIME" +%s)
  [ "$next" -le "$now" ] && next=$(date -d "tomorrow $TIME" +%s)
  echo "⏳ Lần sao lưu tới: $(date -d "@$next" '+%F %T')"
  sleep $((next - now))
  sh /backup/backup.sh || echo "❌ [$(date '+%F %T')] Sao lưu lỗi - xem log phía trên"
done
