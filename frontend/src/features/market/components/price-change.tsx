import { ArrowDownRight, ArrowUpRight, Minus } from 'lucide-react'

import { Badge } from '@/components/ui/badge'
import { useLanguage } from '@/lib/i18n'

import { formatPercent } from '../quote'
import type { PriceChange as Change } from '../types'

const EMPTY = '—'

export function PriceChange({ change }: { change: Change | null }) {
  const { intlLocale } = useLanguage()

  if (!change) return <Badge variant="secondary">{EMPTY}</Badge>

  const variant = change.percent > 0 ? 'success' : change.percent < 0 ? 'destructive' : 'secondary'
  const Icon = change.percent > 0 ? ArrowUpRight : change.percent < 0 ? ArrowDownRight : Minus

  return (
    <Badge variant={variant}>
      <Icon />
      {formatPercent(change.percent, intlLocale)}
    </Badge>
  )
}
