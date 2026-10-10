// Chạy: npm test
const test = require("node:test");
const assert = require("node:assert/strict");

const { selectWatchlist } = require("./crypto-list.job");

// Khối lượng giảm dần theo thứ tự chữ cái: A lớn nhất ... L nhỏ nhất
const candidates = "ABCDEFGHIJKL".split("");
const volumes = new Map(candidates.map((t, i) => [t, 1000 - i * 10]));

test("chưa có watchlist -> lấy đúng top N theo khối lượng", () => {
  assert.deepEqual(selectWatchlist(candidates, volumes, [], 3, 2), ["A", "B", "C"]);
});

test("coin đang theo dõi rơi xuống nhưng vẫn trong top 2N -> được giữ chỗ", () => {
  // E đang ở hạng 5 (< 2N = 6) -> giữ; thêm A, B cho đủ 3
  assert.deepEqual(selectWatchlist(candidates, volumes, ["E"], 3, 2), ["A", "B", "E"]);
});

test("coin rơi khỏi top 2N -> bị thay", () => {
  // K ở hạng 11 (>= 6) -> bỏ
  assert.deepEqual(selectWatchlist(candidates, volumes, ["K", "A"], 3, 2), ["A", "B", "C"]);
});

test("coin không còn giao dịch (không còn trong danh mục) -> bị bỏ", () => {
  assert.deepEqual(selectWatchlist(candidates, volumes, ["ZZZ"], 3, 2), ["A", "B", "C"]);
});

test("nhiều coin cũ cùng đủ điều kiện giữ chỗ -> giữ coin hạng cao hơn, không vượt N", () => {
  assert.deepEqual(selectWatchlist(candidates, volumes, ["F", "E", "D", "C"], 3, 2), ["C", "D", "E"]);
});

test("ít cặp hơn N -> lấy hết", () => {
  assert.deepEqual(selectWatchlist(["A", "B"], volumes, [], 5, 2), ["A", "B"]);
});

test("xếp hạng khối lượng: 1 = lớn nhất, bằng nhau thì theo tên, thiếu khối lượng xếp cuối", () => {
  const { rankByVolume } = require("./crypto-list.job");
  const rank = rankByVolume(["XUSDT", "BUSDT", "AUSDT", "CUSDT"], new Map([["XUSDT", 50], ["BUSDT", 10], ["AUSDT", 10]]));
  assert.deepEqual([...rank], [["XUSDT", 1], ["AUSDT", 2], ["BUSDT", 3], ["CUSDT", 4]]);
});
