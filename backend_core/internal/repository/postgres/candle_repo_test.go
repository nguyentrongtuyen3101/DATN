package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

// Integration test - cần Postgres đã chạy đủ migration, ví dụ:
//
//	TEST_DATABASE_URL="postgres://user:pass@localhost:25432/datn_test?sslmode=disable" go test ./internal/repository/postgres/
//
// Nên dùng DB riêng cho test. Test tự xoá dữ liệu nó tạo ra khi kết thúc.

var ict = time.FixedZone("ICT", 7*60*60)

func vn(s string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04:05", s, ict)
	if err != nil {
		panic(err)
	}
	return t
}

func f(v float64) *float64 { return &v }

type candleFixture struct {
	ctx       context.Context
	pool      *pgxpool.Pool
	symbols   domain.SymbolRepository
	prices    domain.PriceRepository
	candles   domain.CandleRepository
	symbolIDs []string
	stock     *domain.Symbol
	crypto    *domain.Symbol
	index     *domain.Symbol
	testStart time.Time
}

func newCandleFixture(t *testing.T) *candleFixture {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("bỏ qua integration test: chưa đặt TEST_DATABASE_URL")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("không kết nối được DB test: %v", err)
	}

	fx := &candleFixture{
		ctx:     ctx,
		pool:    pool,
		symbols: NewSymbolRepository(pool),
		prices:  NewPriceRepository(pool),
		candles: NewCandleRepository(pool),
		// lùi 1s cho chắc khi giờ app và DB lệch nhẹ
		testStart: time.Now().Add(-time.Second),
	}
	suffix := uuid.NewString()[:6]
	fx.stock = fx.addSymbol(t, "TS"+suffix, "stock")
	fx.crypto = fx.addSymbol(t, "TC"+suffix, "crypto")
	fx.index = fx.addSymbol(t, "TI"+suffix, "index")

	t.Cleanup(func() {
		for _, table := range []string{"candles", "prices", "symbols"} {
			col := "symbol_id"
			if table == "symbols" {
				col = "id"
			}
			if _, err := pool.Exec(ctx, "DELETE FROM "+table+" WHERE "+col+" = ANY($1)", fx.symbolIDs); err != nil {
				t.Errorf("dọn bảng %s lỗi: %v", table, err)
			}
		}
		pool.Close()
	})
	return fx
}

func (fx *candleFixture) addSymbol(t *testing.T, ticker, assetType string) *domain.Symbol {
	t.Helper()
	s := &domain.Symbol{ID: uuid.NewString(), Ticker: ticker, Name: ticker, AssetType: assetType, Exchange: "TEST", IsActive: true}
	if err := fx.symbols.Create(fx.ctx, s); err != nil {
		t.Fatalf("tạo symbol %s lỗi: %v", ticker, err)
	}
	fx.symbolIDs = append(fx.symbolIDs, s.ID)
	return s
}

func (fx *candleFixture) tick(t *testing.T, s *domain.Symbol, at string, price, volume float64, ohlc ...float64) {
	t.Helper()
	p := &domain.Price{ID: uuid.NewString(), SymbolID: s.ID, Price: price, Volume: volume, Source: "test", RecordedAt: vn(at)}
	if len(ohlc) == 3 {
		p.Open, p.High, p.Low = f(ohlc[0]), f(ohlc[1]), f(ohlc[2])
	}
	if err := fx.prices.Save(fx.ctx, p); err != nil {
		t.Fatalf("lưu tick lỗi: %v", err)
	}
}

// aggregate chạy đủ 1 lượt như AggregateCandleUsecase: prices -> 1m -> các khung lớn.
func (fx *candleFixture) aggregate(t *testing.T, since time.Time) (n1m int64) {
	t.Helper()
	n1m, err := fx.candles.AggregateFromPrices(fx.ctx, domain.Timeframe1m, since)
	if err != nil {
		t.Fatalf("AggregateFromPrices lỗi: %v", err)
	}
	prev := domain.Timeframe1m
	for _, tf := range domain.Timeframes[1:] {
		if _, err := fx.candles.RollupFromCandles(fx.ctx, prev, tf, since); err != nil {
			t.Fatalf("RollupFromCandles %s lỗi: %v", tf.Name, err)
		}
		prev = tf
	}
	return n1m
}

func (fx *candleFixture) candlesOf(t *testing.T, s *domain.Symbol, tf domain.Timeframe) map[time.Time]domain.Candle {
	t.Helper()
	list, err := fx.candles.FindRange(fx.ctx, s.ID, tf.Name, time.Time{}, time.Now().Add(24*time.Hour))
	if err != nil {
		t.Fatalf("FindRange lỗi: %v", err)
	}
	m := make(map[time.Time]domain.Candle, len(list))
	for _, c := range list {
		m[c.OpenTime.In(ict)] = c
	}
	return m
}

func assertCandle(t *testing.T, name string, m map[time.Time]domain.Candle, at string, o, h, l, c, v float64) {
	t.Helper()
	got, ok := m[vn(at)]
	if !ok {
		t.Errorf("%s: không có nến lúc %s (có %d nến)", name, at, len(m))
		return
	}
	if got.OpenPrice != o || got.HighPrice != h || got.LowPrice != l || got.ClosePrice != c || got.Volume != v {
		t.Errorf("%s lúc %s: OHLCV = %v/%v/%v/%v/%v, muốn %v/%v/%v/%v/%v",
			name, at, got.OpenPrice, got.HighPrice, got.LowPrice, got.ClosePrice, got.Volume, o, h, l, c, v)
	}
}

func TestCandleAggregation(t *testing.T) {
	fx := newCandleFixture(t)

	// Cổ phiếu: nến SSI tròn phút, có OHLC riêng
	fx.tick(t, fx.stock, "2026-10-09 09:15:00", 100, 1000, 99, 101, 98)
	fx.tick(t, fx.stock, "2026-10-09 09:16:00", 102, 500, 100, 103, 100)
	fx.tick(t, fx.stock, "2026-10-09 14:45:00", 105, 2000, 105, 105, 105)

	// Crypto: nhiều tick trong 1 phút, không có OHLC
	fx.tick(t, fx.crypto, "2026-10-09 10:00:05", 100, 1)
	fx.tick(t, fx.crypto, "2026-10-09 10:00:30", 105, 2)
	fx.tick(t, fx.crypto, "2026-10-09 10:00:50", 99, 1)
	fx.tick(t, fx.crypto, "2026-10-09 10:01:10", 101, 3)
	// 2 tick cùng 1 ngày UTC (08/10) nhưng khác ngày VN -> phải ra 2 nến 1d
	fx.tick(t, fx.crypto, "2026-10-08 23:30:00", 90, 1)
	fx.tick(t, fx.crypto, "2026-10-09 00:30:00", 95, 1)

	// Index: 1 snapshot / phút, volume là lũy kế trong ngày; snapshot của hôm trước không được làm mốc
	fx.tick(t, fx.index, "2026-10-08 14:45:00", 1650, 9999)
	fx.tick(t, fx.index, "2026-10-09 10:00:00", 1700, 100)
	fx.tick(t, fx.index, "2026-10-09 10:01:00", 1710, 150)
	fx.tick(t, fx.index, "2026-10-09 10:02:00", 1705, 400)

	fx.aggregate(t, fx.testStart)

	stock1m := fx.candlesOf(t, fx.stock, domain.Timeframe1m)
	assertCandle(t, "stock 1m giữ nguyên nến SSI", stock1m, "2026-10-09 09:15:00", 99, 101, 98, 100, 1000)
	assertCandle(t, "stock 1d", fx.candlesOf(t, fx.stock, domain.Timeframe1d), "2026-10-09 00:00:00", 99, 105, 98, 105, 3500)
	assertCandle(t, "stock 1h", fx.candlesOf(t, fx.stock, domain.Timeframe1h), "2026-10-09 09:00:00", 99, 103, 98, 102, 1500)

	crypto1m := fx.candlesOf(t, fx.crypto, domain.Timeframe1m)
	assertCandle(t, "crypto 1m", crypto1m, "2026-10-09 10:00:00", 100, 105, 99, 99, 4)
	assertCandle(t, "crypto 1m", crypto1m, "2026-10-09 10:01:00", 101, 101, 101, 101, 3)
	assertCandle(t, "crypto 5m", fx.candlesOf(t, fx.crypto, domain.Timeframe5m), "2026-10-09 10:00:00", 100, 105, 99, 101, 7)

	crypto1d := fx.candlesOf(t, fx.crypto, domain.Timeframe1d)
	assertCandle(t, "crypto 1d theo ngày VN", crypto1d, "2026-10-08 00:00:00", 90, 90, 90, 90, 1)
	assertCandle(t, "crypto 1d theo ngày VN", crypto1d, "2026-10-09 00:00:00", 95, 105, 95, 101, 8)

	index1m := fx.candlesOf(t, fx.index, domain.Timeframe1m)
	assertCandle(t, "index 1m đầu ngày", index1m, "2026-10-09 10:00:00", 1700, 1700, 1700, 1700, 100)
	assertCandle(t, "index 1m mở = snapshot trước", index1m, "2026-10-09 10:01:00", 1700, 1710, 1700, 1710, 50)
	assertCandle(t, "index 1m", index1m, "2026-10-09 10:02:00", 1710, 1710, 1705, 1705, 250)
	assertCandle(t, "index 5m", fx.candlesOf(t, fx.index, domain.Timeframe5m), "2026-10-09 10:00:00", 1700, 1710, 1700, 1705, 400)
	assertCandle(t, "index 1d = lũy kế cuối ngày", fx.candlesOf(t, fx.index, domain.Timeframe1d), "2026-10-09 00:00:00", 1700, 1710, 1700, 1705, 400)

	// Chạy lại từ cùng mốc: upsert, không sinh nến trùng
	fx.aggregate(t, fx.testStart)
	if got := len(fx.candlesOf(t, fx.crypto, domain.Timeframe1m)); got != 4 {
		t.Errorf("crypto 1m sau khi chạy lại: %d nến, muốn 4", got)
	}

	// Tick đến muộn: chỉ khung chứa nó được tính lại, các khung khác giữ nguyên
	// Lấy giờ của DB (ingested_at do DB ghi) để mốc nằm đúng giữa các tick cũ và tick muộn
	var lateStart time.Time
	if err := fx.pool.QueryRow(fx.ctx, "SELECT clock_timestamp()").Scan(&lateStart); err != nil {
		t.Fatalf("lấy giờ DB lỗi: %v", err)
	}
	fx.tick(t, fx.crypto, "2026-10-09 10:00:55", 120, 1)
	if n := fx.aggregate(t, lateStart); n != 1 {
		t.Errorf("tick muộn: gộp lại %d nến 1m, muốn đúng 1", n)
	}
	assertCandle(t, "crypto 1m sau tick muộn", fx.candlesOf(t, fx.crypto, domain.Timeframe1m), "2026-10-09 10:00:00", 100, 120, 99, 120, 5)
	assertCandle(t, "crypto 5m sau tick muộn", fx.candlesOf(t, fx.crypto, domain.Timeframe5m), "2026-10-09 10:00:00", 100, 120, 99, 101, 8)

	// FindLatest trả về N nến cuối theo thứ tự cũ -> mới
	latest, err := fx.candles.FindLatest(fx.ctx, fx.crypto.ID, domain.Timeframe1m.Name, 2)
	if err != nil {
		t.Fatalf("FindLatest lỗi: %v", err)
	}
	if len(latest) != 2 || !latest[0].OpenTime.Equal(vn("2026-10-09 10:00:00")) || !latest[1].OpenTime.Equal(vn("2026-10-09 10:01:00")) {
		t.Errorf("FindLatest trả về sai: %+v", latest)
	}
}
