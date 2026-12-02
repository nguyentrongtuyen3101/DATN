"""
Giải thích từng dự đoán: đặc trưng nào đẩy dự đoán lên / xuống bao nhiêu.

Dùng SHAP của chính XGBoost (pred_contribs): dự đoán = bias + tổng đóng góp của từng đặc trưng, nên đóng góp
cộng lại đúng bằng dự đoán (không phải ước lượng). Giao diện đổi tên đặc trưng + giá trị thành câu dễ hiểu.
"""

import numpy as np
import pandas as pd
import xgboost as xgb

# tod_sin + tod_cos là 1 thông tin (giờ trong ngày) tách 2 cột cho mô hình -> gộp lại khi giải thích
TIME_OF_DAY = "time_of_day"
_TIME_PARTS = ("tod_sin", "tod_cos")


def explain(model: xgb.XGBRegressor, X: pd.DataFrame, minute_of_day: np.ndarray, top: int = 3) -> list[list[dict]]:
    """
    Mỗi dòng của X -> tối đa `top` yếu tố đóng góp lớn nhất (theo trị tuyệt đối), dạng
    {"feature", "value", "contribution"}; contribution > 0 là đẩy dự đoán tăng (đơn vị log-return).
    minute_of_day: phút trong ngày (giờ VN) của từng dòng - giá trị hiển thị cho yếu tố giờ trong ngày.
    """
    if X.empty:
        return []
    contribs = model.get_booster().predict(xgb.DMatrix(X), pred_contribs=True)[:, :-1]  # bỏ cột bias
    columns = list(X.columns)
    time_idx = [columns.index(c) for c in _TIME_PARTS if c in columns]
    other_idx = [i for i, c in enumerate(columns) if c not in _TIME_PARTS]

    out = []
    for row in range(len(X)):
        items = [
            {"feature": columns[i], "value": float(X.iat[row, i]), "contribution": float(contribs[row, i])}
            for i in other_idx
        ]
        if time_idx:
            items.append(
                {
                    "feature": TIME_OF_DAY,
                    "value": float(minute_of_day[row]),
                    "contribution": float(contribs[row, time_idx].sum()),
                }
            )
        items.sort(key=lambda it: -abs(it["contribution"]))
        out.append(items[:top])
    return out
