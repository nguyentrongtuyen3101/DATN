// Chạy: npm test
const test = require("node:test");
const assert = require("node:assert/strict");

const { backfillWindow, klineRowToPrice } = require("./binance-backfill");

const MIN = 60 * 1000;
const DAY = 24 * 60 * MIN;
const now = Date.parse("2026-10-12T11:19:30Z");

test("không có mốc / hở dưới 2 phút -> không lấy bù", () => {
  assert.equal(backfillWindow(null, now, DAY), null);
  assert.equal(backfillWindow(now - 90 * 1000, now, DAY), null);
});

test("lấy bù từ đầu phút của lần cuối nhận dữ liệu tới hiện tại", () => {
  const last = Date.parse("2026-10-12T09:34:52Z");
  assert.deepEqual(backfillWindow(last, now, DAY), { from: Date.parse("2026-10-12T09:34:00Z"), to: now });
});

test("tắt quá lâu -> chỉ lấy bù trong giới hạn gần nhất", () => {
  assert.deepEqual(backfillWindow(now - 3 * DAY, now, DAY), { from: now - DAY, to: now });
});

test("dòng /api/v3/klines -> cùng shape với nến WebSocket, đánh dấu đã đóng", () => {
  const t = Date.parse("2026-10-12T09:35:00Z");
  const row = [t, "62000.1", "62050", "61990", "62010.5", "12.5", t + MIN - 1, "775000", 321, "6", "372000", "0"];
  const p = klineRowToPrice("BTCUSDT", row);
  assert.equal(p.symbol, "BTCUSDT");
  assert.equal(p.recorded_at, "2026-10-12T09:35:00.000Z");
  assert.deepEqual([p.open, p.high, p.low, p.close, p.price, p.volume], [62000.1, 62050, 61990, 62010.5, 62010.5, 12.5]);
  assert.equal(p.source, "binance");
  assert.deepEqual(p.metadata, { isClosed: true, trades: 321, quoteVolume: 775000 });
});
