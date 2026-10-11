import { Star } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { useCurrentUser } from '@/features/auth'
import type { MarketSymbol } from '@/features/symbols'
import { login } from '@/lib/auth'
import { cn } from '@/lib/utils'

import { useToggleWatchlist, useWatchlist } from '../hooks'

/** Nút thêm / bỏ mã khỏi danh sách yêu thích. Guest bấm -> đăng nhập. */
export function WatchlistButton({ symbol }: { symbol: MarketSymbol }) {
  const { t } = useTranslation()
  const { isAuthenticated, isLoading, hasRole } = useCurrentUser()
  const { data: watchlist } = useWatchlist()
  const toggle = useToggleWatchlist()

  if (isLoading) return null
  const canUse = isAuthenticated && hasRole('user')
  const watched = watchlist?.some((s) => s.ticker === symbol.ticker) ?? false

  return (
    <div className="flex items-center gap-2">
      <Button
        size="sm"
        variant="outline"
        aria-pressed={watched}
        title={canUse ? undefined : t('watchlist.loginHint')}
        onClick={() => (canUse ? toggle.mutate({ symbol, watched }) : void login())}
      >
        <Star className={cn(watched && 'fill-brand text-brand')} />
        {t(watched ? 'watchlist.remove' : 'watchlist.add')}
      </Button>
      {toggle.error && <span className="text-destructive text-xs">{toggle.error.message}</span>}
    </div>
  )
}
