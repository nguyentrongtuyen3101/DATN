import { useId } from 'react'

import { cn } from '@/lib/utils'

const WIDTH = 100
const HEIGHT = 36

/**
 * Biểu đồ đường mini (SVG thuần, không cần thư viện), tô màu theo xu hướng.
 * lineOnly: chỉ vẽ đường, màu lấy theo màu chữ (currentColor) - để ô chứa nó đổi màu được khi rê chuột.
 */
export function Sparkline({
  values,
  trend,
  lineOnly = false,
  className,
}: {
  values: number[]
  trend: 'up' | 'down' | 'flat'
  lineOnly?: boolean
  className?: string
}) {
  const gradientId = useId()
  if (values.length < 2) return <div className={cn('h-9', className)} />

  const min = Math.min(...values)
  const max = Math.max(...values)
  const range = max - min || 1
  const points = values.map((v, i) => {
    const x = (i / (values.length - 1)) * WIDTH
    const y = HEIGHT - 2 - ((v - min) / range) * (HEIGHT - 4)
    return `${x.toFixed(2)},${y.toFixed(2)}`
  })
  const line = `M${points.join(' L')}`
  const area = `${line} L${WIDTH},${HEIGHT} L0,${HEIGHT} Z`
  const color = lineOnly
    ? 'currentColor'
    : trend === 'up'
      ? 'var(--up)'
      : trend === 'down'
        ? 'var(--down)'
        : 'var(--muted-foreground)'

  return (
    <svg
      viewBox={`0 0 ${WIDTH} ${HEIGHT}`}
      preserveAspectRatio="none"
      className={cn('h-9 w-full', className)}
      aria-hidden="true"
    >
      <defs>
        <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={color} stopOpacity="0.28" />
          <stop offset="100%" stopColor={color} stopOpacity="0" />
        </linearGradient>
      </defs>
      {!lineOnly && <path d={area} fill={`url(#${gradientId})`} />}
      <path
        d={line}
        fill="none"
        stroke={color}
        strokeWidth="1.5"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  )
}
