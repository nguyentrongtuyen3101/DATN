/**
 * Rate limiter đơn giản: đảm bảo 2 lần gọi liên tiếp cách nhau tối thiểu minIntervalMs.
 * Mỗi lần gọi "đặt chỗ" 1 slot thời gian rồi chờ tới slot đó, nên dù có hàng nghìn
 * request bắn cùng lúc (Promise.allSettled) thì chúng vẫn được xếp hàng tuần tự.
 */
const createRateLimiter = (minIntervalMs) => {
  let nextSlot = 0;

  return async () => {
    const now = Date.now();
    const slot = Math.max(now, nextSlot);
    nextSlot = slot + minIntervalMs;

    if (slot > now) {
      await new Promise((resolve) => setTimeout(resolve, slot - now));
    }
  };
};

module.exports = { createRateLimiter };
