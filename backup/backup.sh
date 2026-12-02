#!/bin/sh
# Sao lưu 1 lần, chạy trong container "backup" (image postgres:17 - có sẵn pg_dump đúng phiên bản DB).
# Kết quả: /backups/<YYYY-MM-DD_HHMM>/ gồm
#   db.dump        - toàn bộ DB (pg_dump dạng nén -Fc, khôi phục bằng pg_restore)
#   collector.tgz  - mốc lần cuối nhận dữ liệu Binance (để collector tự lấy bù sau khi khôi phục)
#   ml_models.tgz  - file mô hình đang dùng (không có thì ML service tự train lại)
#   env.tgz        - các file .env (KHÔNG có trong git - chứa mật khẩu, giữ thư mục backups cẩn thận)
#   info.txt       - thời điểm, dung lượng, phiên bản migration
# Giữ BACKUP_KEEP bản gần nhất. Ghi vào thư mục tạm rồi mới đổi tên: bản lỗi giữa chừng không bị coi là bản tốt.
# Chạy tay: docker compose exec backup sh /backup/backup.sh
set -eu

KEEP="${BACKUP_KEEP:-7}"
STAMP="$(date +%Y-%m-%d_%H%M)"
DIR="/backups/$STAMP"
TMP="$DIR.partial"
started=$(date +%s)

echo "💾 [$(date '+%F %T')] Bắt đầu sao lưu -> backups/$STAMP"
mkdir -p "$TMP"

pg_dump -Fc --no-owner -f "$TMP/db.dump"
tar czf "$TMP/collector.tgz" -C /volumes/collector .
tar czf "$TMP/ml_models.tgz" -C /volumes/ml_models .
tar czf "$TMP/env.tgz" -C /project-env .

{
  echo "time: $(date --iso-8601=seconds)"
  echo "database: $PGDATABASE"
  echo "migration: $(psql -Atc 'SELECT version FROM schema_migrations' 2>/dev/null || echo '?')"
  echo "db_size: $(psql -Atc "SELECT pg_size_pretty(pg_database_size(current_database()))" 2>/dev/null || echo '?')"
  du -h "$TMP"/* | sed 's|/backups/[^/]*/||'
} > "$TMP/info.txt"

mv "$TMP" "$DIR"
echo "✅ [$(date '+%F %T')] Sao lưu xong trong $(( $(date +%s) - started ))s: $(du -sh "$DIR" | cut -f1)"

# Bản lỗi dở dang của lần trước (container bị tắt giữa chừng)
for partial in /backups/*.partial; do
  [ -e "$partial" ] && [ "$partial" != "$TMP" ] && rm -rf -- "$partial"
done
# Giữ KEEP bản mới nhất (tên thư mục theo thời gian -> sắp xếp chữ = sắp xếp thời gian)
ls -1d /backups/20??-??-??_???? 2>/dev/null | sort | head -n "-$KEEP" | while read -r old; do
  echo "🧹 Xoá bản cũ: $(basename "$old")"
  rm -rf -- "$old"
done
