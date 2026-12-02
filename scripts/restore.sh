#!/usr/bin/env bash
# Khôi phục OrcaVision từ 1 bản sao lưu (thư mục do service "backup" tạo trong backups/).
# Dùng khi chuyển sang máy mới (đã cài Docker + clone code) hoặc khi DB hỏng.
#
#   scripts/restore.sh backups/2026-12-02_0330
#
# Các bước: trả lại file .env còn thiếu (không ghi đè file đang có) -> tạo volume -> dừng các service đang ghi
# dữ liệu -> khôi phục DB (GHI ĐÈ dữ liệu hiện có) -> khôi phục mốc collector + file mô hình -> bật toàn bộ.
set -euo pipefail

BACKUP="${1:-}"
cd "$(dirname "$0")/.."
if [[ -z "$BACKUP" || ! -f "$BACKUP/db.dump" ]]; then
  echo "Cách dùng: scripts/restore.sh backups/<YYYY-MM-DD_HHMM>   (thư mục phải có db.dump)"
  ls -1d backups/20* 2>/dev/null | sed 's/^/  có sẵn: /' || true
  exit 1
fi
BACKUP="$(cd "$BACKUP" && pwd)"

cat "$BACKUP/info.txt" 2>/dev/null || true
echo
echo "⚠️  Dữ liệu trong DB hiện tại sẽ bị THAY bằng bản sao lưu này."
read -r -p "Gõ  khoi phuc  để tiếp tục: " answer
[[ "$answer" == "khoi phuc" ]] || { echo "Đã huỷ."; exit 1; }

echo "1/5 File .env"
tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT
tar xzf "$BACKUP/env.tgz" -C "$tmp"
for f in .env backend_core/.env Data_Collector/.env frontend/.env.local; do
  if [[ -f "$f" ]]; then
    echo "   giữ nguyên $f (đã có)"
  elif [[ -f "$tmp/$f" ]]; then
    mkdir -p "$(dirname "$f")"
    cp "$tmp/$f" "$f"
    echo "   đã trả lại $f"
  fi
done

echo "2/5 Volume"
docker volume create postgres_data >/dev/null
docker volume create rabbitmq_data >/dev/null
for v in collector_data ml_models; do
  # Nhãn của Docker Compose: compose nhận volume này là của project, không báo "created outside"
  docker volume create --label com.docker.compose.project=orcavision \
    --label "com.docker.compose.volume=$v" "orcavision_$v" >/dev/null
done

echo "3/5 Dừng các service ghi dữ liệu, bật Postgres"
docker compose stop data-collector backend ml-service backup >/dev/null 2>&1 || true
docker compose up -d --wait postgres

echo "4/5 Khôi phục DB (có thể mất vài phút)"
set -a
# shellcheck disable=SC1091
. ./.env
set +a
docker compose exec -T postgres pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" \
  --clean --if-exists --no-owner < "$BACKUP/db.dump"

echo "5/5 Mốc collector + file mô hình"
for pair in collector_data:collector.tgz ml_models:ml_models.tgz; do
  volume="orcavision_${pair%%:*}"
  archive="${pair##*:}"
  [[ -f "$BACKUP/$archive" ]] || continue
  docker run --rm -v "$volume:/v" -v "$BACKUP:/b:ro" alpine \
    sh -c "find /v -mindepth 1 -delete && tar xzf /b/$archive -C /v"
done

docker compose up -d --build
echo "✅ Đã khôi phục từ $(basename "$BACKUP"). Crypto bị lỡ trong lúc chuyển (tối đa 24 giờ) sẽ được tự lấy bù."
