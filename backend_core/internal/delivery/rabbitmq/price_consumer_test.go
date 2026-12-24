package rabbitmq

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestShardOfIsStablePerSymbolAndSpreads(t *testing.T) {
	if shardOf("HPG", 4) != shardOf("HPG", 4) {
		t.Fatal("cùng mã phải luôn vào cùng worker (giữ thứ tự cập nhật của 1 nến)")
	}
	used := map[int]bool{}
	for _, s := range []string{"HPG", "VCB", "FPT", "BTCUSDT", "ETHUSDT", "VNINDEX", "SSI", "MWG", "ACB", "TCB"} {
		w := shardOf(s, 4)
		if w < 0 || w >= 4 {
			t.Fatalf("worker %d ngoài khoảng", w)
		}
		used[w] = true
	}
	if len(used) < 3 {
		t.Errorf("10 mã chỉ rơi vào %d/4 worker, chia không đều", len(used))
	}
}

var errDB, errData = errors.New("db"), errors.New("data")

func isDB(err error) bool { return errors.Is(err, errDB) }

func TestRetryTransient(t *testing.T) {
	fast := retryPolicy{min: time.Millisecond, max: 2 * time.Millisecond, giveUp: time.Second}

	calls := 0
	err := retryTransient(context.Background(), fast, isDB, func() error {
		if calls++; calls < 4 {
			return errDB
		}
		return nil
	})
	if err != nil || calls != 4 {
		t.Errorf("DB lỗi 3 lần rồi lên: err=%v, gọi %d lần, muốn thành công sau 4 lần", err, calls)
	}

	calls = 0
	if err := retryTransient(context.Background(), fast, isDB, func() error { calls++; return errData }); !errors.Is(err, errData) || calls != 1 {
		t.Errorf("lỗi dữ liệu phải trả về ngay (vào DLQ): err=%v, gọi %d lần", err, calls)
	}

	short := retryPolicy{min: time.Millisecond, max: time.Millisecond, giveUp: 20 * time.Millisecond}
	if err := retryTransient(context.Background(), short, isDB, func() error { return errDB }); !errors.Is(err, errDB) {
		t.Errorf("DB lỗi mãi phải bỏ cuộc sau giveUp, nhận %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls = 0
	slow := retryPolicy{min: time.Hour, max: time.Hour, giveUp: time.Hour}
	if err := retryTransient(ctx, slow, isDB, func() error { calls++; return errDB }); !errors.Is(err, errDB) || calls != 1 {
		t.Errorf("backend đang tắt: phải dừng chờ ngay, err=%v, gọi %d lần", err, calls)
	}
}
