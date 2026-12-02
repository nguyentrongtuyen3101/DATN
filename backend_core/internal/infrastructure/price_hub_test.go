package infrastructure

import (
	"testing"
	"time"

	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
)

func tick(ticker string, price float64) domain.PriceTick {
	return domain.PriceTick{Ticker: ticker, Price: price, RecordedAt: time.Now()}
}

func TestPriceHub_DeliversOnlySubscribedTickers(t *testing.T) {
	hub := NewPriceHub()
	ch, cancel := hub.Subscribe([]string{"BTCUSDT", "HNXIndex"})
	defer cancel()

	hub.Publish(tick("ETHUSDT", 1)) // không đăng ký
	hub.Publish(tick("BTCUSDT", 2))
	hub.Publish(tick("hnxindex", 3)) // khác hoa / thường -> mã khác
	hub.Publish(tick("HNXIndex", 4))

	for _, want := range []float64{2, 4} {
		select {
		case got := <-ch:
			if got.Price != want {
				t.Fatalf("nhận giá %v, muốn %v", got.Price, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("không nhận được tick giá %v", want)
		}
	}
	select {
	case got := <-ch:
		t.Fatalf("nhận thừa tick %+v", got)
	default:
	}
}

func TestPriceHub_CancelStopsDeliveryAndClosesChannel(t *testing.T) {
	hub := NewPriceHub()
	ch, cancel := hub.Subscribe([]string{"BTCUSDT"})
	cancel()
	cancel() // gọi 2 lần không panic

	hub.Publish(tick("BTCUSDT", 1))
	if _, ok := <-ch; ok {
		t.Fatal("kênh phải bị đóng sau khi huỷ")
	}
}

func TestPriceHub_SlowSubscriberDoesNotBlockPublish(t *testing.T) {
	hub := NewPriceHub()
	_, cancel := hub.Subscribe([]string{"BTCUSDT"}) // không bao giờ đọc
	defer cancel()

	done := make(chan struct{})
	go func() {
		for i := 0; i < subscriberBuffer*10; i++ {
			hub.Publish(tick("BTCUSDT", float64(i)))
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Publish bị chặn bởi client không đọc")
	}
}

func TestPriceHub_CloseEndsAllSubscribers(t *testing.T) {
	hub := NewPriceHub()
	ch1, cancel1 := hub.Subscribe([]string{"A", "B"})
	ch2, cancel2 := hub.Subscribe([]string{"B"})
	hub.Close()
	hub.Close() // đóng 2 lần không panic

	for i, ch := range []<-chan domain.PriceTick{ch1, ch2} {
		if _, ok := <-ch; ok {
			t.Errorf("kênh %d phải bị đóng khi hub đóng", i+1)
		}
	}
	cancel1() // huỷ sau khi hub đã đóng không panic (không đóng kênh lần 2)
	cancel2()

	ch3, _ := hub.Subscribe([]string{"A"})
	if _, ok := <-ch3; ok {
		t.Error("đăng ký sau khi hub đóng phải nhận kênh đã đóng")
	}
	hub.Publish(tick("A", 1)) // không panic
}

func TestPriceHub_SkipsTicksOlderThanLastPublished(t *testing.T) {
	hub := NewPriceHub()
	ch, cancel := hub.Subscribe([]string{"BTCUSDT"})
	defer cancel()

	now := time.Now().Truncate(time.Minute)
	at := func(price float64, ago time.Duration) domain.PriceTick {
		return domain.PriceTick{Ticker: "BTCUSDT", Price: price, RecordedAt: now.Add(-ago)}
	}
	hub.Publish(at(1, 0))
	hub.Publish(at(2, 30*time.Minute)) // nến lấy bù của nửa tiếng trước -> không phát
	hub.Publish(at(3, 0))              // cùng phút (cập nhật nến đang chạy) -> vẫn phát

	for _, want := range []float64{1, 3} {
		if got := <-ch; got.Price != want {
			t.Fatalf("nhận giá %v, muốn %v", got.Price, want)
		}
	}
	select {
	case got := <-ch:
		t.Fatalf("nhận thừa tick %+v", got)
	default:
	}
}
