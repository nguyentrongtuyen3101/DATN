/*
 * Lưới ô kiểu editorial (như mục "How I work" của bản thiết kế): các ô nằm liền nhau, chung đường kẻ mảnh,
 * không bo góc, không khoảng hở. Lưới vẽ cạnh trên + trái, mỗi ô vẽ cạnh phải + dưới -> đường kẻ không bị đôi.
 * Rê chuột / focus: cả ô chuyển nền cam chữ đen (phần tử con có màu riêng thêm group-hover:text-ink).
 */
export const TILE_GRID = 'grid border-t border-l'
export const TILE =
  'bg-card border-r border-b p-5 outline-none transition-colors duration-200 hover:bg-orange hover:text-ink focus-visible:bg-orange focus-visible:text-ink'
