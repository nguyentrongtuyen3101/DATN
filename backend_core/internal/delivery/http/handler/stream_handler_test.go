package handler

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/nguyentrongtuyen3101/backend_core/internal/domain"
	"github.com/nguyentrongtuyen3101/backend_core/internal/infrastructure"
)

func TestStreamPrices_SendsEventsForSubscribedSymbols(t *testing.T) {
	gin.SetMode(gin.TestMode)
	hub := infrastructure.NewPriceHub()
	r := gin.New()
	r.GET("/stream", NewStreamHandler(hub).StreamPrices)
	srv := httptest.NewServer(r)
	defer srv.Close()
	defer hub.Close() // kết thúc luồng SSE trước khi đóng server

	resp, err := http.Get(srv.URL + "/stream?symbols=BTCUSDT,%20BTCUSDT")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}

	reader := bufio.NewReader(resp.Body)
	if line, _ := reader.ReadString('\n'); !strings.HasPrefix(line, ": connected") {
		t.Fatalf("dòng đầu = %q, muốn ': connected'", line)
	}

	// Chờ handler đăng ký xong rồi mới phát (phát trước khi đăng ký thì không ai nhận)
	open := 1.5
	deadline := time.Now().Add(2 * time.Second)
	var event, data string
	for event == "" && time.Now().Before(deadline) {
		hub.Publish(domain.PriceTick{Ticker: "ETHUSDT", Price: 9}) // mã không đăng ký -> không được gửi
		hub.Publish(domain.PriceTick{Ticker: "BTCUSDT", Price: 100, Open: &open, RecordedAt: time.Unix(0, 0)})
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(line, "event: ") {
			event = strings.TrimSpace(strings.TrimPrefix(line, "event: "))
			dataLine, _ := reader.ReadString('\n')
			data = strings.TrimPrefix(strings.TrimSpace(dataLine), "data: ")
		}
	}

	if event != "price" {
		t.Fatalf("event = %q, muốn price", event)
	}
	var got LatestPriceResponse
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatalf("data không phải JSON hợp lệ: %q", data)
	}
	if got.Ticker != "BTCUSDT" || got.Price != 100 || got.Open == nil || *got.Open != 1.5 {
		t.Fatalf("data = %+v", got)
	}
}

func TestStreamPrices_RejectsInvalidSymbols(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/stream", NewStreamHandler(infrastructure.NewPriceHub()).StreamPrices)

	tooMany := make([]string, maxStreamSymbols+1)
	for i := range tooMany {
		tooMany[i] = "S" + strconv.Itoa(i)
	}

	for name, query := range map[string]string{
		"thiếu tham số":       "",
		"chỉ có dấu phẩy":     url.QueryEscape(" , "),
		"vượt số mã cho phép": strings.Join(tooMany, ","),
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/stream?symbols="+query, nil))
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: HTTP %d, muốn 400", name, w.Code)
		}
	}
}
