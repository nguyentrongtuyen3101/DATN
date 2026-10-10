import { useEffect, useRef } from 'react'

/**
 * Mốc vô hình đặt cuối danh sách: cuộn tới gần (trước ~1 màn hình) thì gọi onLoadMore.
 * Dùng cho danh sách dài kiểu "cuộn tới đâu hiện tới đó".
 *
 * Observer được tạo lại mỗi khi onLoadMore đổi (mỗi lần danh sách dài thêm). Observer mới báo ngay
 * nếu mốc vẫn đang trong tầm nhìn -> trên màn hình cao, danh sách tự nạp tiếp tới khi lấp đầy thay vì
 * đứng yên (observer cũ chỉ báo khi trạng thái nhìn thấy thay đổi, mốc đang thấy sẵn thì không báo nữa).
 */
export function LoadMoreTrigger({
  onLoadMore,
  disabled = false,
}: {
  onLoadMore: () => void
  disabled?: boolean
}) {
  const ref = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const node = ref.current
    if (!node || disabled) return

    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) onLoadMore()
      },
      { rootMargin: '0px 0px 600px 0px' },
    )
    observer.observe(node)
    return () => observer.disconnect()
  }, [onLoadMore, disabled])

  return <div ref={ref} aria-hidden="true" className="h-px" />
}
