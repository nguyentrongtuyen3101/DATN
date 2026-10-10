// Chạy: npm test
const test = require("node:test");
const assert = require("node:assert/strict");

const { expectedPageRows, isPageShort } = require("./symbol-list.job");

test("số dòng phải có mỗi trang theo totalRecord (HOSE: 1950 dòng, trang 1000)", () => {
  assert.equal(expectedPageRows(1950, 1), 1000);
  assert.equal(expectedPageRows(1950, 2), 950); // trang 2 rỗng / hụt -> phải thử lại, không coi là hết
  assert.equal(expectedPageRows(1950, 3), 0);
});

test("sàn không có dữ liệu hoặc ít hơn 1 trang", () => {
  assert.equal(expectedPageRows(0, 1), 0);
  assert.equal(expectedPageRows(320, 1), 320);
});

test("trang hụt: rỗng hoặc thiếu nhiều -> lỗi; lệch vài dòng như totalRecord của SSI -> chấp nhận", () => {
  assert.equal(isPageShort(0, 950), true); // trang 2 HOSE trả rỗng
  assert.equal(isPageShort(0, 3), true); // trang cuối ít dòng nhưng rỗng
  assert.equal(isPageShort(448, 450), false); // HNX báo 450, luôn trả 448
  assert.equal(isPageShort(90, 91), false);
  assert.equal(isPageShort(800, 1000), true);
});
