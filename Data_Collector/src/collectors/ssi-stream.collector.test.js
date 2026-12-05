const { test } = require("node:test");
const assert = require("node:assert/strict");

const ssiStream = require("./ssi-stream.collector");

test("bản tin mang thời điểm gần đây -> mã được tính là đang có streaming", () => {
  ssiStream.lastSeen.clear();
  ssiStream.markSeen("VNINDEX", Date.now() - 30 * 1000);
  assert.equal(ssiStream.isFresh("VNINDEX"), true);
});

test("bản tin cũ lặp lại (thời điểm đứng yên) -> không tính, để job REST lấy bù", () => {
  ssiStream.lastSeen.clear();
  ssiStream.markSeen("VNINDEX", Date.now() - 10 * 60 * 1000);
  assert.equal(ssiStream.isFresh("VNINDEX"), false);
});
