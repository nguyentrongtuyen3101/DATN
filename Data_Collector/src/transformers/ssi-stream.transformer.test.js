// Chạy: npm test
const test = require("node:test");
const assert = require("node:assert/strict");

const { parseBroadcast, toTrade, toIndexPrice, TradeBarBuilder } = require("./ssi-stream.transformer");

const trade = (time, price, lastVol, totalVol, date = "12/10/2026") =>
  toTrade({ Symbol: "HPG", TradingDate: date, Time: time, LastPrice: price, LastVol: lastVol, TotalVol: totalVol });

test("đọc message Broadcast: Content là chuỗi JSON lồng trong chuỗi JSON", () => {
  const raw = JSON.stringify({ DataType: "X-TRADE", Content: JSON.stringify({ Symbol: "HPG", LastPrice: 20100 }) });
  assert.deepEqual(parseBroadcast(raw), { type: "X-TRADE", content: { Symbol: "HPG", LastPrice: 20100 } });
});

test("lệnh đầu ngày -> gửi ngay, khối lượng tính từ 0; các lệnh trong phút gộp OHLC", () => {
  const b = new TradeBarBuilder();
  assert.equal(b.apply(trade("09:15:02", 20000, 1000, 1000)).volume, 1000);
  const bar = b.apply(trade("09:15:40", 20200, 500, 1500));
  assert.equal(bar.open, 20000);
  assert.equal(bar.high, 20200);
  assert.equal(bar.close, 20200);
  assert.equal(bar.volume, 1500);
  assert.equal(bar.timestamp, "2026-10-12T02:15:00.000Z"); // 09:15 giờ VN
});

test("sang phút mới: khối lượng = TotalVol - TotalVol cuối phút trước, kể cả khi lỡ message", () => {
  const b = new TradeBarBuilder();
  b.apply(trade("09:15:02", 20000, 1000, 1000));
  b.apply(trade("09:15:50", 20100, 2000, 3000));
  // lỡ 1 lệnh 300 cp lúc 09:16:10, nhận lệnh kế tiếp với TotalVol đã gồm cả lệnh bị lỡ
  const bar = b.apply(trade("09:16:30", 19900, 200, 3500));
  assert.equal(bar.volume, 500);
  assert.equal(bar.open, 19900);
});

test("vừa kết nối giữa phiên -> phút đầu chỉ làm mốc, không gửi; phút sau gửi đúng khối lượng", () => {
  const b = new TradeBarBuilder();
  assert.equal(b.apply(trade("10:05:20", 20000, 100, 5_000_000)), null);
  assert.equal(b.apply(trade("10:05:50", 20050, 400, 5_000_400)), null);
  const bar = b.apply(trade("10:06:05", 20100, 600, 5_001_000));
  assert.equal(bar.volume, 600);
});

test("lệnh trễ của phút đã qua bị bỏ qua; reset() quên mốc", () => {
  const b = new TradeBarBuilder();
  b.apply(trade("09:15:02", 20000, 1000, 1000));
  b.apply(trade("09:16:02", 20100, 100, 1100));
  assert.equal(b.apply(trade("09:15:59", 19000, 50, 1050)), null);
  b.reset();
  assert.equal(b.apply(trade("09:17:00", 20000, 10, 1200)), null); // sau reset lại là "vừa kết nối"
});

test("chỉ số MI -> 1 snapshot / phút, khối lượng lũy kế", () => {
  const p = toIndexPrice({ IndexId: "VNINDEX", IndexValue: 1735.09, TotalQtty: 745542163, TradingDate: "09/10/2026", Time: "14:05:37", Change: -3.88 });
  assert.equal(p.symbol, "VNINDEX");
  assert.equal(p.price, 1735.09);
  assert.equal(p.volume, 745542163);
  assert.equal(p.timestamp, "2026-10-09T07:05:00.000Z");
  assert.equal(toIndexPrice({ IndexId: "VNINDEX", IndexValue: 0, TradingDate: "09/10/2026", Time: "14:05:37" }), null);
});
