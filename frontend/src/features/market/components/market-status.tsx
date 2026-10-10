import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { cn } from '@/lib/utils'

import { getVnMarketSession } from '../quote'

/** Trạng thái phiên giao dịch chứng khoán VN, tự cập nhật mỗi 30 giây. */
export function MarketStatus() {
  const { t } = useTranslation()
  const [status, setStatus] = useState(() => getVnMarketSession())

  useEffect(() => {
    const timer = setInterval(() => setStatus(getVnMarketSession()), 30_000)
    return () => clearInterval(timer)
  }, [])

  return (
    <span className="bg-secondary inline-flex w-fit items-center gap-2 rounded-full border px-3 py-1 text-xs font-medium">
      <span className="relative flex size-2">
        {status === 'open' && (
          <span className="bg-up absolute inline-flex size-full animate-ping rounded-full opacity-60" />
        )}
        <span
          className={cn(
            'relative inline-flex size-2 rounded-full',
            status === 'open' && 'bg-up',
            status === 'break' && 'bg-orange',
            (status === 'closed' || status === 'preOpen') && 'bg-muted-foreground',
          )}
        />
      </span>
      {t('market.session.exchange')} · {t(`market.session.${status}`)}
    </span>
  )
}
