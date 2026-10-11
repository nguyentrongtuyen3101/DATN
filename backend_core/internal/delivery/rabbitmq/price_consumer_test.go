package rabbitmq

import "testing"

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
