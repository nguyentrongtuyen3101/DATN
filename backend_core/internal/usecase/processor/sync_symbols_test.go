package processor

import (
	"context"
	"testing"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// fakeSymbolRepo ghi lại lô và loại tài sản bị yêu cầu ngừng.
type fakeSymbolRepo struct {
	domain.SymbolRepository // các method không dùng tới trong test
	active                  int64
	gotBatch                []domain.Symbol
	gotDeactivate           string
	called                  bool
}

func (f *fakeSymbolRepo) CountActive(context.Context, string) (int64, error) { return f.active, nil }

func (f *fakeSymbolRepo) SyncBatch(_ context.Context, s []domain.Symbol, deactivate string) (domain.SymbolSyncResult, error) {
	f.called, f.gotBatch, f.gotDeactivate = true, s, deactivate
	return domain.SymbolSyncResult{Upserted: int64(len(s))}, nil
}

func stocks(tickers ...string) []SymbolItem {
	items := make([]SymbolItem, len(tickers))
	for i, t := range tickers {
		items[i] = SymbolItem{Ticker: t, Name: "Công ty " + t, AssetType: "stock", Exchange: "HOSE"}
	}
	return items
}

func TestSyncSymbols_NormalizesAndDedupes(t *testing.T) {
	repo := &fakeSymbolRepo{}
	items := append(stocks("FPT", "VCB"),
		SymbolItem{Ticker: "  FPT ", Name: "CTCP FPT   mới", AssetType: "stock", Exchange: "HOSE"},   // trùng -> giữ bản sau
		SymbolItem{Ticker: "", AssetType: "stock"},                                                   // rỗng -> bỏ
		SymbolItem{Ticker: "XYZ", AssetType: "bond"},                                                 // loại sai -> bỏ
		SymbolItem{Ticker: "HNXIndex", Name: "", AssetType: "index", Exchange: "HNX", Tracked: true}, // giữ hoa thường, thiếu tên -> dùng mã
	)

	if _, err := NewSyncSymbolsUsecase(repo).Handle(context.Background(), SyncSymbolsInput{Source: "ssi", Items: items}); err != nil {
		t.Fatal(err)
	}
	if len(repo.gotBatch) != 3 {
		t.Fatalf("lô có %d mã, muốn 3: %+v", len(repo.gotBatch), repo.gotBatch)
	}
	if got := repo.gotBatch[0]; got.Ticker != "FPT" || got.Name != "CTCP FPT mới" {
		t.Errorf("FPT trùng phải lấy bản sau + gộp khoảng trắng, nhận %+v", got)
	}
	if got := repo.gotBatch[2]; got.Ticker != "HNXIndex" || got.Name != "HNXIndex" || !got.IsTracked {
		t.Errorf("chỉ số phải giữ hoa thường, dùng mã khi thiếu tên, giữ cờ tracked; nhận %+v", got)
	}
	if repo.gotDeactivate != "" {
		t.Errorf("lô không đầy đủ thì không được ngừng mã nào, nhận %q", repo.gotDeactivate)
	}
}

func TestSyncSymbols_CompleteSnapshotDeactivates(t *testing.T) {
	repo := &fakeSymbolRepo{active: 3}
	_, err := NewSyncSymbolsUsecase(repo).Handle(context.Background(), SyncSymbolsInput{
		Source: "ssi", Complete: true, AssetType: "stock", Items: stocks("FPT", "VCB"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if repo.gotDeactivate != "stock" {
		t.Errorf("danh sách đầy đủ (2/3 mã) phải ngừng mã thiếu, nhận deactivate=%q", repo.gotDeactivate)
	}
}

func TestSyncSymbols_GuardAgainstSuspiciouslySmallSnapshot(t *testing.T) {
	// SSI trả thiếu bất thường: 7 mã trong khi đang có 1800 -> vẫn upsert nhưng không ngừng mã nào
	repo := &fakeSymbolRepo{active: 1800}
	_, err := NewSyncSymbolsUsecase(repo).Handle(context.Background(), SyncSymbolsInput{
		Source: "ssi", Complete: true, AssetType: "stock", Items: stocks("A", "B", "C", "D", "E", "F", "G"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !repo.called || repo.gotDeactivate != "" {
		t.Errorf("phải upsert nhưng không ngừng mã nào, nhận called=%t deactivate=%q", repo.called, repo.gotDeactivate)
	}
}

func TestSyncSymbols_CompleteSnapshotFiltersOtherAssetTypes(t *testing.T) {
	repo := &fakeSymbolRepo{}
	items := append(stocks("FPT"), SymbolItem{Ticker: "BTCUSDT", AssetType: "crypto"})
	_, err := NewSyncSymbolsUsecase(repo).Handle(context.Background(), SyncSymbolsInput{
		Source: "ssi", Complete: true, AssetType: "stock", Items: items,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.gotBatch) != 1 || repo.gotBatch[0].Ticker != "FPT" {
		t.Errorf("danh sách đầy đủ cổ phiếu chỉ được chứa cổ phiếu, nhận %+v", repo.gotBatch)
	}
}

func TestSyncSymbols_CompleteRequiresAssetType(t *testing.T) {
	_, err := NewSyncSymbolsUsecase(&fakeSymbolRepo{}).Handle(context.Background(), SyncSymbolsInput{
		Complete: true, Items: stocks("FPT"),
	})
	if err == nil {
		t.Fatal("danh sách đầy đủ thiếu assetType phải lỗi (không biết ngừng mã loại nào)")
	}
}

func TestSyncSymbols_VolumeRank(t *testing.T) {
	repo := &fakeSymbolRepo{}
	rank := func(v int32) *int32 { return &v }
	items := []SymbolItem{
		{Ticker: "BTCUSDT", AssetType: "crypto", VolumeRank: rank(1)},
		{Ticker: "ETHUSDT", AssetType: "crypto", VolumeRank: rank(0)}, // hạng sai -> coi như không gửi
		{Ticker: "BNBUSDT", AssetType: "crypto"},
	}
	if _, err := NewSyncSymbolsUsecase(repo).Handle(context.Background(), SyncSymbolsInput{Source: "binance", Items: items}); err != nil {
		t.Fatal(err)
	}
	if r := repo.gotBatch[0].VolumeRank; r == nil || *r != 1 {
		t.Errorf("BTCUSDT phải giữ hạng 1, nhận %v", r)
	}
	if repo.gotBatch[1].VolumeRank != nil || repo.gotBatch[2].VolumeRank != nil {
		t.Errorf("hạng < 1 hoặc không gửi phải là nil, nhận %v / %v", repo.gotBatch[1].VolumeRank, repo.gotBatch[2].VolumeRank)
	}
}
