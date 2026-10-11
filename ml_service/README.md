# ML Prediction Service

Dự đoán % thay đổi giá bằng **XGBoost**, 3 mô hình riêng cho 3 loại tài sản:

| Mô hình | Nến | Dự đoán | Ghi chú |
|---|---|---|---|
| `crypto` | 5 phút | 1 giờ tới (12 nến) | 24/7; bỏ coin < 1.000 USDT / nến hoặc giá < 0,01 |
| `stock` | 5 phút | 30 phút giao dịch tới (6 nến) | theo phiên 09:00-11:30, 13:00-14:45; bỏ mã < 50 triệu VND / nến |
| `index` | 5 phút | 30 phút giao dịch tới (6 nến) | không dùng volume (volume chỉ số là lũy kế trong ngày) |

Luồng dữ liệu:

```
Postgres candles ──(train: mỗi đêm / chạy tay)──► mô hình (models/<loại>/)
ml-service-queue ──(tín hiệu nến 5 phút mới)────► đọc nến mới nhất ──► dự đoán ──► Postgres predictions
                                                                                     │
                                                         Backend Go /predictions/{mã} ◄┘
```

- **Nhãn** = log-return sau `horizon` nến, lấy thẳng từ dữ liệu (không đánh nhãn tay).
- **Đặc trưng**: return 1-24 nến, biến động, RSI, MACD, Bollinger %B, vị trí giá trong nến, volume (trừ chỉ số), giờ trong ngày, thứ.
- **Đánh giá walk-forward**: nửa đầu dữ liệu chỉ để train, nửa sau chia 4 đoạn kiểm tra theo thời gian, có khoảng đệm `horizon` nến (không rò rỉ tương lai).
- **Mô hình mới kém hơn bản đang dùng** (skill thấp hơn > 0,02) thì không thay, trừ khi `--force`. Giữ 2 phiên bản gần nhất.
- **confidence** ghi vào bảng `predictions` = tỉ lệ đúng chiều (dir_acc) của mô hình trong walk-forward.

## Cài đặt

Khuyến nghị **Python 3.12 / 3.13** (3.14 có thể chưa có bản cài sẵn của xgboost / pandas).

```bash
cd ml_service
python3.12 -m venv .venv && source .venv/bin/activate
pip install -r requirements.txt
cp .env.example .env   # điền DATABASE_URL, RABBITMQ_URL
```

Backend phải chạy migration `000011` trước (unique index cho bảng predictions): `cd backend_core && make migrate-up`.

## Chạy

```bash
# Test (dữ liệu giả lập, không cần DB)
pytest -q

# Train - in chỉ số walk-forward, lưu models/<loại>/<phiên bản>/meta.json
python -m app.train crypto
python -m app.train all
python -m app.train stock --force      # thay mô hình đang dùng kể cả khi kém hơn
python -m app.train crypto --days 7    # chỉ dùng 7 ngày gần nhất

# Dự đoán thử (không ghi DB) / ghi DB
python -m app.predict all --dry-run
python -m app.predict crypto

# Service: tự train mô hình còn thiếu lúc khởi động, train lại theo TRAIN_CRON, dự đoán khi có nến mới
uvicorn app.main:app --port 8000
```

API của service (nội bộ, frontend không gọi trực tiếp):

| | |
|---|---|
| `GET /health` | mô hình đang dùng của từng loại |
| `GET /models` | chỉ số walk-forward, dữ liệu, độ quan trọng đặc trưng |
| `POST /train/{loại}?force=false` | train nền ngay |
| `POST /predict/{loại}` | dự đoán ngay |

## Đọc kết quả train

```
Đúng chiều tăng/giảm (dir_acc) : 0.532   (0.5 = đoán bừa)
Skill so với 'giá không đổi'   : +0.0120 (> 0 là tốt hơn)
```

- `dir_acc` > 0,5 và `skill` > 0 là mô hình có học được gì đó. Với dữ liệu giá ngắn hạn, dir_acc 0,52-0,56 đã là kết quả thực tế; cao bất thường (> 0,7) thường là rò rỉ dữ liệu.
- Dữ liệu càng dài kết quả càng đáng tin: vài ngày dữ liệu chỉ đủ để kiểm tra hệ thống chạy đúng.
- Ít hơn `MIN_TRAIN_ROWS` (2.000) mẫu thì không train.
