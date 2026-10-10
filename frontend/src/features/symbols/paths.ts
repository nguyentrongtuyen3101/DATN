/** Đường dẫn trang chi tiết của 1 mã - dùng chung cho mọi nơi dẫn tới trang này. */
export const symbolDetailPath = (ticker: string) => `/symbols/${encodeURIComponent(ticker)}`
