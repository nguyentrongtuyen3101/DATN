-- ML service ghi thêm: giá lúc dự đoán (để đo đúng chiều khi tới hạn), khoảng dự đoán 80%
-- và các yếu tố đóng góp nhiều nhất vào dự đoán ([{feature, value, contribution}])
ALTER TABLE predictions
    ADD COLUMN base_price NUMERIC(30,12),
    ADD COLUMN lower_price NUMERIC(30,12),
    ADD COLUMN upper_price NUMERIC(30,12),
    ADD COLUMN explanation JSONB;
