import type { ReactNode } from 'react'

import { cn } from '@/lib/utils'

type SectionHeadingProps = {
  /** Số thứ tự hiện trong nhãn nhỏ phía trên ("01 / ..."), bỏ trống thì chỉ hiện chấm cam */
  index?: number
  title: string
  /** Nội dung bên phải tiêu đề (ghi chú, nút "xem tất cả"...) */
  aside?: ReactNode
  className?: string
}

/** Tiêu đề section kiểu editorial: nhãn nhỏ màu cam + tiêu đề in hoa nét đậm. */
export function SectionHeading({ index, title, aside, className }: SectionHeadingProps) {
  return (
    <div
      className={cn(
        'flex flex-col gap-1 border-b pb-3 sm:flex-row sm:items-end sm:justify-between sm:gap-4',
        className,
      )}
    >
      <div className="min-w-0">
        <p className="eyebrow flex items-center gap-2">
          <span aria-hidden="true" className="bg-orange inline-block size-1.5" />
          {index !== undefined && <span>{String(index).padStart(2, '0')}</span>}
        </p>
        <h2 className="display mt-1 text-3xl sm:text-4xl">{title}</h2>
      </div>
      {aside && <div className="text-muted-foreground text-xs sm:shrink-0">{aside}</div>}
    </div>
  )
}
