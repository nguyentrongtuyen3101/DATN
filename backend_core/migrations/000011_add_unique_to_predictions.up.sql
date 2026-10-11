-- ML service chạy lại cùng mô hình cho cùng thời điểm dự đoán thì cập nhật dòng cũ (upsert) thay vì sinh trùng
CREATE UNIQUE INDEX uq_predictions_symbol_model_target ON predictions (symbol_id, model_name, target_time);
