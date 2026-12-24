"""
Train XGBoost + đánh giá walk-forward + lưu / nạp mô hình.

Walk-forward: chia theo THỜI GIAN, không trộn ngẫu nhiên (trộn thì mô hình "nhìn thấy tương lai", điểm cao
giả). Mỗi lượt train trên quá khứ, kiểm tra trên đoạn kế tiếp; bỏ một khoảng đệm = horizon nến giữa 2 phần
vì nhãn của những nến cuối tập train đã chứa giá thuộc tập kiểm tra.
"""

import json
import logging
import shutil
from datetime import datetime, timezone
from pathlib import Path

import numpy as np
import pandas as pd
import xgboost as xgb

log = logging.getLogger(__name__)

XGB_PARAMS = dict(
    n_estimators=600,
    max_depth=5,
    learning_rate=0.05,
    subsample=0.8,
    colsample_bytree=0.8,
    min_child_weight=20,
    reg_lambda=1.0,
    tree_method="hist",
    objective="reg:squarederror",
)
EARLY_STOPPING_ROUNDS = 50
# Return có đuôi rất dài (tin tức, pump / dump) -> cắt nhãn ở phân vị 0,5% / 99,5% khi train cho mô hình
# không bị vài điểm cực đoan kéo lệch
TARGET_CLIP_QUANTILE = 0.005
# Mô hình mới kém hơn mô hình đang dùng quá mức này (theo skill) thì không thay, trừ khi train với --force
PROMOTE_TOLERANCE = 0.02
# Số dòng tối thiểu để so mô hình mới / cũ trên cùng dữ liệu (ít hơn: nhiễu quá, dùng skill tự báo)
COMPARE_MIN_ROWS = 300
# ... VÀ số nến (mốc thời gian) tối thiểu - truyền vào compare_with_current, train dùng nửa ngày giao dịch. 300 dòng
# của crypto chỉ là 2 - 3 nến (~150 mã / nến): 24/12/2026 bản mới được so trên 3 nến (10 phút) rồi thay bản cũ.
# Giữ ~1 tuần phiên bản (train mỗi ngày): backfill cần đúng mô hình đang chạy lúc hệ thống ngừng để bù dự đoán
KEEP_VERSIONS = 7
# Khoảng dự đoán 80%: mô hình phân vị (quantile regression) dự đoán phân vị 10% và 90% của return
QUANTILES = (0.1, 0.9)


def regression_metrics(y_true: np.ndarray, y_pred: np.ndarray, guess_up: bool | None = None) -> dict:
    """
    mae / rmse: sai số return dự đoán; dir_acc: tỉ lệ đoán đúng chiều tăng / giảm (bỏ mẫu đứng giá);
    dir_baseline: dir_acc của cách đoán "luôn theo chiều chiếm đa số lúc train" (guess_up = chiều đó, xem
    majority_up; None -> NaN) - mốc không nhìn trước tương lai, đúng bằng điểm của mô hình chỉ học thuộc xu hướng
    giai đoạn train. dir_acc chỉ có ý nghĩa khi vượt cả 0,5 lẫn mức này. (Trước 24/12/2026 lấy chiều chiếm đa số của
    chính đoạn kiểm tra = biết trước tương lai, mô hình nào cũng thua);
    mae_naive: sai số của cách đoán "giá không đổi"; skill = 1 - mae / mae_naive (> 0 là tốt hơn đoán bừa
    "không đổi"); corr: tương quan giữa dự đoán và thực tế.
    """
    y_true = np.asarray(y_true, dtype=float)
    y_pred = np.asarray(y_pred, dtype=float)
    err = y_pred - y_true
    mae = float(np.mean(np.abs(err)))
    mae_naive = float(np.mean(np.abs(y_true)))
    moving = y_true != 0
    dir_acc = float(np.mean(np.sign(y_pred[moving]) == np.sign(y_true[moving]))) if moving.any() else float("nan")
    if moving.any() and guess_up is not None:
        dir_baseline = float(np.mean((y_true[moving] > 0) == guess_up))
    else:
        dir_baseline = float("nan")
    corr = float(np.corrcoef(y_pred, y_true)[0, 1]) if len(y_true) > 2 and np.std(y_pred) > 0 else float("nan")
    return {
        "n": int(len(y_true)),
        "mae": mae,
        "rmse": float(np.sqrt(np.mean(err**2))),
        "mae_naive": mae_naive,
        "skill": 1 - mae / mae_naive if mae_naive > 0 else float("nan"),
        "dir_acc": dir_acc,
        "dir_baseline": dir_baseline,
        "corr": corr,
    }


def majority_up(y: pd.Series | np.ndarray) -> bool | None:
    """Chiều chiếm đa số (bỏ mẫu đứng giá): True = tăng nhiều hơn giảm; None = không có mẫu nào biến động."""
    y = np.asarray(y, dtype=float)
    moving = y[(y != 0) & ~np.isnan(y)]
    return bool(np.mean(moving > 0) >= 0.5) if len(moving) else None


def _clip_target(y: pd.Series) -> pd.Series:
    lo, hi = y.quantile([TARGET_CLIP_QUANTILE, 1 - TARGET_CLIP_QUANTILE])
    return y.clip(lo, hi)


def _drift_free(y: pd.Series, reference: pd.Series | None = None) -> pd.Series:
    """
    Nhãn đã cắt đuôi, trừ đi trung bình (xu hướng chung) của `reference` (mặc định chính y): mô hình chỉ học phần
    lệch khỏi xu hướng, không học thuộc xu hướng của giai đoạn train. Giả định chuẩn cho dự đoán ngắn hạn: giá đi
    ngẫu nhiên không trôi về 1 phía. Trước đây mô hình crypto học tuần sập 12/10/2026 (-0,36%/giờ) thành hằng số
    base_score -0,043%/giờ và đoán GIẢM 99,6% số lần - dir_acc ~50% chỉ là tỉ lệ số lần giá giảm.
    """
    y = _clip_target(y)
    ref = y if reference is None else _clip_target(reference)
    return y - float(ref.mean())


def _fit(X: pd.DataFrame, y: pd.Series, times: pd.Series, n_jobs: int, n_estimators: int | None = None):
    """
    n_estimators = None: tách 15% cuối (theo thời gian) làm tập dừng sớm, trả về (model, số cây tốt nhất).
    Có n_estimators: train đúng chừng đó cây trên toàn bộ dữ liệu.
    """
    if n_estimators is not None:
        model = xgb.XGBRegressor(**{**XGB_PARAMS, "n_estimators": n_estimators}, n_jobs=n_jobs)
        model.fit(X, _drift_free(y), verbose=False)
        return model, n_estimators

    cut = times.quantile(0.85)
    fit_mask = (times < cut).to_numpy()
    # Xu hướng lấy từ phần train (không dùng tập dừng sớm - đó là "tương lai" của phần train)
    y = _drift_free(y, reference=y[fit_mask])
    model = xgb.XGBRegressor(**XGB_PARAMS, n_jobs=n_jobs, early_stopping_rounds=EARLY_STOPPING_ROUNDS)
    model.fit(X[fit_mask], y[fit_mask], eval_set=[(X[~fit_mask], y[~fit_mask])], verbose=False)
    return model, int(model.best_iteration) + 1


def interval_metrics(y_true: np.ndarray, bounds: np.ndarray) -> dict:
    """coverage: tỉ lệ giá thật nằm trong khoảng dự đoán (mong muốn ~0,8); interval_width: độ rộng TB (log-return)."""
    y_true = np.asarray(y_true, dtype=float)
    lo, hi = np.sort(np.asarray(bounds, dtype=float), axis=1).T
    return {
        "coverage": float(np.mean((y_true >= lo) & (y_true <= hi))),
        "interval_width": float(np.mean(hi - lo)),
    }


def fit_quantile(X: pd.DataFrame, y: pd.Series, n_jobs: int, n_estimators: int) -> xgb.XGBRegressor:
    """1 mô hình, 2 đầu ra: phân vị QUANTILES của return (cận dưới / cận trên khoảng dự đoán)."""
    model = xgb.XGBRegressor(
        **{**XGB_PARAMS, "objective": "reg:quantileerror", "n_estimators": n_estimators},
        quantile_alpha=np.array(QUANTILES),
        n_jobs=n_jobs,
    )
    # Cùng cách bỏ xu hướng như mô hình chính: khoảng dự đoán bao quanh dự đoán chính
    model.fit(X, _drift_free(y), verbose=False)
    return model


def walk_forward(
    data: pd.DataFrame, features: list[str], horizon: int, n_folds: int = 4, n_jobs: int = 2
) -> tuple[list[dict], list[int], xgb.XGBRegressor | None]:
    """
    Nửa đầu dữ liệu (theo thời gian) chỉ dùng để train; nửa sau chia n_folds đoạn kiểm tra liên tiếp, mỗi
    đoạn được kiểm tra bằng mô hình train trên toàn bộ dữ liệu trước nó (trừ khoảng đệm horizon mốc thời gian).
    Trả về (chỉ số từng lượt, số cây tốt nhất từng lượt, mô hình của lượt cuối - chưa thấy đoạn kiểm tra cuối,
    dùng để so với mô hình đang chạy trong compare_with_current).
    """
    times = np.sort(data["open_time"].unique())
    edges = np.linspace(len(times) // 2, len(times), n_folds + 1).astype(int)
    folds, best_iterations = [], []
    last_model = None

    for i in range(n_folds):
        test_lo, test_hi = edges[i], edges[i + 1]
        train_hi = test_lo - horizon
        if train_hi <= 0 or test_hi <= test_lo:
            continue
        train = data[data["open_time"] < times[train_hi]]
        test_mask = data["open_time"] >= times[test_lo]
        if test_hi < len(times):
            test_mask &= data["open_time"] < times[test_hi]
        test = data[test_mask]
        if len(train) < 200 or test.empty:
            continue

        model, best = _fit(train[features], train["target"], train["open_time"], n_jobs)
        metrics = regression_metrics(test["target"], model.predict(test[features]), majority_up(train["target"]))
        quantile = fit_quantile(train[features], train["target"], n_jobs, best)
        metrics.update(interval_metrics(test["target"], quantile.predict(test[features])))
        metrics.update(
            fold=i + 1,
            train_rows=int(len(train)),
            test_from=str(pd.Timestamp(times[test_lo])),
            test_to=str(pd.Timestamp(times[test_hi - 1])),
            n_estimators=best,
        )
        log.info(
            "  lượt %d: train %d dòng, kiểm tra %d dòng -> dir_acc %.3f, skill %.4f, khoảng 80%% phủ %.3f",
            i + 1, len(train), len(test), metrics["dir_acc"], metrics["skill"], metrics["coverage"],
        )
        folds.append(metrics)
        best_iterations.append(best)
        last_model = model
    return folds, best_iterations, last_model


def compare_with_current(
    registry: "ModelRegistry",
    asset: str,
    data: pd.DataFrame,
    folds: list[dict],
    fold_model: xgb.XGBRegressor | None,
    features: list[str],
    min_bars: int = 1,
) -> dict | None:
    """
    So mô hình mới với mô hình đang chạy TRÊN CÙNG DỮ LIỆU: các dòng mới hơn dữ liệu mô hình cũ đã học và nằm
    trong đoạn kiểm tra cuối của walk-forward - cả mô hình cũ lẫn mô hình của lượt cuối đều chưa thấy chúng.
    (So skill tự báo của 2 bản là so trên 2 giai đoạn khác nhau: giai đoạn mới khó đoán hơn thì bản mới luôn
    "kém" và bản cũ bị giữ mãi - chỉ số đã kẹt mô hình 4/12/2026 như vậy.)
    None = không so được (chưa có bản cũ, bản cũ thiếu thông tin, dữ liệu mới ít hơn COMPARE_MIN_ROWS dòng hoặc
    min_bars nến) -> dùng skill tự báo.
    """
    loaded = registry.load_current(asset)
    if loaded is None or fold_model is None or not folds:
        return None
    old_model, old_meta = loaded
    old_to = (old_meta.get("data") or {}).get("to")
    old_features = old_meta.get("features")
    if not old_to or not old_features or not set(old_features) <= set(data.columns):
        return None

    mask = (data["open_time"] > pd.Timestamp(old_to)) & (data["open_time"] >= pd.Timestamp(folds[-1]["test_from"]))
    rows = data[mask].dropna(subset=old_features)
    if len(rows) < COMPARE_MIN_ROWS or rows["open_time"].nunique() < min_bars:
        return None

    def score(model: xgb.XGBRegressor, cols: list[str]) -> dict:
        m = regression_metrics(rows["target"], model.predict(rows[cols]))
        return {"skill": m["skill"], "dir_acc": m["dir_acc"], "mae": m["mae"]}

    return {
        "rows": int(len(rows)),
        "bars": int(rows["open_time"].nunique()),
        "from": str(rows["open_time"].min()),
        "to": str(rows["open_time"].max()),
        "old_version": old_meta.get("version"),
        "new": score(fold_model, features),
        "old": score(old_model, old_features),
    }


def summarize(folds: list[dict]) -> dict:
    """Trung bình các lượt, có trọng số theo số mẫu kiểm tra."""
    if not folds:
        return {}
    weights = np.array([f["n"] for f in folds], dtype=float)
    keys = ["mae", "rmse", "mae_naive", "skill", "dir_acc", "dir_baseline", "corr", "coverage", "interval_width"]
    out = {"n": int(weights.sum()), "folds": len(folds)}
    for k in keys:
        values = np.array([f.get(k, np.nan) for f in folds], dtype=float)
        ok = ~np.isnan(values)
        out[k] = float(np.average(values[ok], weights=weights[ok])) if ok.any() else float("nan")
    return out


def fit_final(data: pd.DataFrame, features: list[str], best_iterations: list[int], n_jobs: int):
    """Mô hình dùng thật: train trên toàn bộ dữ liệu, số cây = trung vị số cây tốt nhất của các lượt (+10%)."""
    n_estimators = int(np.median(best_iterations) * 1.1) + 1 if best_iterations else 200
    model, _ = _fit(data[features], data["target"], data["open_time"], n_jobs, n_estimators=n_estimators)
    return model, n_estimators


class ModelRegistry:
    """
    models/<loại tài sản>/<phiên bản>/{model.json, quantile.json, meta.json} + models/<loại>/current.json trỏ tới phiên bản
    đang dùng. Lưu bằng định dạng JSON của XGBoost (an toàn, không chạy code khi nạp như pickle).
    """

    def __init__(self, root: str | Path):
        self.root = Path(root)

    def _asset_dir(self, asset: str) -> Path:
        return self.root / asset

    def current_meta(self, asset: str) -> dict | None:
        pointer = self._asset_dir(asset) / "current.json"
        if not pointer.exists():
            return None
        version = json.loads(pointer.read_text())["version"]
        meta_path = self._asset_dir(asset) / version / "meta.json"
        return json.loads(meta_path.read_text()) if meta_path.exists() else None

    def load_current(self, asset: str) -> tuple[xgb.XGBRegressor, dict] | None:
        meta = self.current_meta(asset)
        if meta is None:
            return None
        return self.load_version(asset, meta), meta

    def versions(self, asset: str) -> list[dict]:
        """meta.json của mọi phiên bản còn giữ (kể cả bản không được dùng), cũ -> mới."""
        root = self._asset_dir(asset)
        if not root.exists():
            return []
        metas = []
        for meta_path in sorted(root.glob("*/meta.json")):
            try:
                metas.append(json.loads(meta_path.read_text()))
            except (OSError, ValueError):
                log.warning("Bỏ qua %s: không đọc được", meta_path)
        return metas

    def load_version(self, asset: str, meta: dict) -> xgb.XGBRegressor:
        model = xgb.XGBRegressor()
        model.load_model(self._asset_dir(asset) / meta["version"] / "model.json")
        return model

    def load_quantile(self, asset: str, meta: dict) -> xgb.XGBRegressor | None:
        """Mô hình khoảng dự đoán của phiên bản meta; None với phiên bản cũ chưa có."""
        path = self._asset_dir(asset) / meta["version"] / "quantile.json"
        if not path.exists():
            return None
        model = xgb.XGBRegressor()
        model.load_model(path)
        return model

    def save(
        self,
        asset: str,
        model: xgb.XGBRegressor,
        meta: dict,
        force: bool = False,
        quantile_model: xgb.XGBRegressor | None = None,
        comparison: dict | None = None,
    ) -> dict:
        """
        Lưu phiên bản mới; chỉ đặt làm phiên bản đang dùng nếu không kém hơn bản cũ (hoặc force).
        comparison (compare_with_current): so trên cùng dữ liệu; không có thì so skill tự báo của 2 bản.
        """
        base = datetime.now(timezone.utc).strftime("%Y%m%dT%H%M%S")
        version, n = base, 1
        while (self._asset_dir(asset) / version).exists():  # 2 lần train trong cùng 1 giây
            n += 1
            version = f"{base}-{n}"
        meta = {**meta, "version": version, "model_name": f"xgb-{asset}-{version}"}

        current = self.current_meta(asset)
        if comparison is not None:
            new_skill, old_skill = comparison["new"]["skill"], comparison["old"]["skill"]
        else:
            new_skill = meta["metrics"].get("skill", float("nan"))
            old_skill = current["metrics"].get("skill", float("nan")) if current else float("nan")
        worse = current is not None and not np.isnan(old_skill) and (
            np.isnan(new_skill) or new_skill < old_skill - PROMOTE_TOLERANCE
        )
        meta["promoted"] = force or not worse
        meta["promotion"] = {
            "basis": "same_data" if comparison is not None else "own_test",
            "new_skill": new_skill,
            "old_skill": old_skill if current else None,
            "comparison": comparison,
        }
        meta["previous_version"] = current["version"] if current else None

        target = self._asset_dir(asset) / version
        target.mkdir(parents=True, exist_ok=True)
        model.save_model(target / "model.json")
        if quantile_model is not None:
            quantile_model.save_model(target / "quantile.json")
        (target / "meta.json").write_text(json.dumps(meta, indent=2, ensure_ascii=False))

        if meta["promoted"]:
            (self._asset_dir(asset) / "current.json").write_text(json.dumps({"version": version}))
            self._prune(asset, keep={version, meta["previous_version"]})
        else:
            log.warning(
                "Mô hình mới %s (skill %.4f) kém hơn bản đang dùng %s (skill %.4f, %s): giữ bản cũ, dùng --force để thay",
                version, new_skill, current["version"], old_skill,
                "cùng dữ liệu" if comparison is not None else "skill tự báo",
            )
        return meta

    def _prune(self, asset: str, keep: set):
        """Giữ KEEP_VERSIONS phiên bản mới nhất + bản đang dùng / bản trước đó (quay lại nếu cần, backfill)."""
        versions = sorted(p for p in self._asset_dir(asset).iterdir() if p.is_dir())
        for path in versions[:-KEEP_VERSIONS]:
            if path.name not in keep:
                shutil.rmtree(path, ignore_errors=True)
