import { Search } from 'lucide-react'
import { useDeferredValue, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import { LoadMoreTrigger } from '@/components/load-more-trigger'
import { EmptyState, ErrorState, LoadingState } from '@/components/page-state'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { MarketStatus, TickerCard } from '@/features/market'
import { SymbolTable, useSymbols, type AssetType, type MarketSymbol } from '@/features/symbols'
import { cn } from '@/lib/utils'

// ~1800 cổ phiếu đã tải về trong 1 request; dựng hết 1 lần thì bảng nặng -> hiện dần theo cuộn
const PAGE_SIZE = 50

// Chỉ số hiện thành thẻ trên trang chủ (chỉ số chung của 3 sàn + VN30), theo thứ tự này.
// Đây là lựa chọn giao diện: danh mục đủ ~30 chỉ số lấy tự động từ SSI, xem ở tab "Chỉ số" của bảng mã.
const FEATURED_INDICES = ['VNINDEX', 'VN30', 'HNXIndex', 'HNXUpcomIndex']

// Số coin hiện thành thẻ: top theo khối lượng 24h (hệ thống lấy giá mọi cặp, trang chủ chỉ hiện top)
const TOP_CRYPTO = 10

const ASSET_TYPES: AssetType[] = ['stock', 'crypto', 'index']

// Tab + từ khoá của bảng mã lưu trên URL (?tab=crypto&q=btc): vào chi tiết 1 mã rồi quay lại vẫn đúng tab
const parseAssetType = (value: string | null): AssetType =>
  ASSET_TYPES.find((type) => type === value) ?? 'stock'

// Số dòng bảng mã đã hiện lần cuối, giữ trong bộ nhớ suốt phiên dùng app: quay lại trang chủ thì bảng còn
// đủ dòng như lúc rời đi, khôi phục vị trí cuộn mới tới đúng chỗ
let lastPaging = { filterKey: '', count: PAGE_SIZE }

/**
 * featured: chỉ hiện các mã này theo đúng thứ tự (mã chưa có trong danh mục thì bỏ qua);
 * không có -> `top` mã có giá, hạng khối lượng cao nhất (chưa có hạng thì xếp sau, theo ABC).
 */
function pickTickers(symbols: MarketSymbol[], featured?: string[], top = TOP_CRYPTO) {
  if (!featured) {
    return symbols
      .filter((s) => s.tracked)
      .sort(
        (a, b) => (a.rank ?? Infinity) - (b.rank ?? Infinity) || a.ticker.localeCompare(b.ticker),
      )
      .slice(0, top)
  }
  const byTicker = new Map(symbols.map((s) => [s.ticker, s]))
  return featured.flatMap((ticker) => byTicker.get(ticker) ?? [])
}

export function HomePage() {
  const { t } = useTranslation()

  return (
    <div className="space-y-8">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('market.overview.title')}</h1>
          <p className="text-muted-foreground mt-1">{t('market.overview.subtitle')}</p>
        </div>
        <MarketStatus />
      </div>

      <TickerSection
        title={t('market.sections.index')}
        assetType="index"
        featured={FEATURED_INDICES}
        gridClassName="lg:grid-cols-4"
      />
      <TickerSection
        title={t('market.sections.crypto')}
        assetType="crypto"
        gridClassName="lg:grid-cols-5"
      />
      <SymbolBrowser />
    </div>
  )
}

function TickerSection({
  title,
  assetType,
  featured,
  gridClassName,
}: {
  title: string
  assetType: AssetType
  featured?: string[]
  gridClassName: string
}) {
  const { data = [], isPending, error } = useSymbols({ assetType })
  const symbols = useMemo(() => pickTickers(data, featured), [data, featured])

  return (
    <section className="space-y-3">
      <h2 className="text-muted-foreground text-xs font-semibold tracking-wider uppercase">
        {title}
      </h2>
      {error ? (
        <ErrorState error={error} />
      ) : (
        <div className={cn('grid grid-cols-2 gap-3', gridClassName)}>
          {isPending
            ? Array.from({ length: featured?.length ?? TOP_CRYPTO }, (_, i) => (
                <Skeleton key={i} className="h-[178px] rounded-xl" />
              ))
            : symbols.map((s) => (
                <TickerCard
                  key={s.ticker}
                  ticker={s.ticker}
                  name={s.name}
                  assetType={s.assetType}
                  exchange={s.exchange}
                />
              ))}
        </div>
      )}
    </section>
  )
}

function SymbolBrowser() {
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()
  const assetType = parseAssetType(searchParams.get('tab'))
  const keyword = searchParams.get('q') ?? ''
  const deferredKeyword = useDeferredValue(keyword)
  // replace: đổi tab / gõ tìm kiếm không tạo thêm mục lịch sử, nút Back vẫn về trang trước đó
  const updateParams = (changes: Record<string, string>) =>
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        for (const [key, value] of Object.entries(changes)) {
          if (value) next.set(key, value)
          else next.delete(key)
        }
        return next
      },
      { replace: true, preventScrollReset: true },
    )
  const { data: symbols = [], isPending, error } = useSymbols({ assetType })

  const matched = useMemo(() => {
    const q = deferredKeyword.trim().toLowerCase()
    if (!q) return symbols
    return symbols.filter(
      (s) => s.ticker.toLowerCase().includes(q) || s.name.toLowerCase().includes(q),
    )
  }, [symbols, deferredKeyword])

  // Đổi bộ lọc thì quay về trang đầu. Lưu kèm khoá bộ lọc thay vì reset bằng effect
  // -> không có 1 lần render thừa với số dòng cũ.
  const filterKey = `${assetType}|${deferredKeyword}`
  const [paging, setPaging] = useState(() =>
    lastPaging.filterKey === filterKey ? lastPaging : { filterKey, count: PAGE_SIZE },
  )
  const visibleCount = paging.filterKey === filterKey ? paging.count : PAGE_SIZE
  const hasMore = visibleCount < matched.length
  const loadMore = () => {
    lastPaging = { filterKey, count: visibleCount + PAGE_SIZE }
    setPaging(lastPaging)
  }

  return (
    <Card>
      <CardHeader className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <CardTitle>
          {t('symbols.title')}
          {!isPending && (
            <span className="text-muted-foreground ml-2 font-normal">{matched.length}</span>
          )}
        </CardTitle>
        <div className="flex flex-col gap-2 sm:flex-row">
          <Tabs
            value={assetType}
            onValueChange={(v) => updateParams({ tab: v === 'stock' ? '' : v })}
          >
            <TabsList>
              {ASSET_TYPES.map((type) => (
                <TabsTrigger key={type} value={type}>
                  {t(`symbols.assetType.${type}`)}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
          <div className="relative">
            <Search className="text-muted-foreground absolute top-1/2 left-2.5 size-4 -translate-y-1/2" />
            <Input
              value={keyword}
              onChange={(e) => updateParams({ q: e.target.value })}
              placeholder={t('symbols.searchPlaceholder')}
              className="pl-8 sm:w-64"
            />
          </div>
        </div>
      </CardHeader>
      <CardContent>
        {isPending ? (
          <LoadingState />
        ) : error ? (
          <ErrorState error={error} />
        ) : matched.length === 0 ? (
          <EmptyState>{t('symbols.empty')}</EmptyState>
        ) : (
          <>
            <SymbolTable symbols={matched.slice(0, visibleCount)} />
            <LoadMoreTrigger onLoadMore={loadMore} disabled={!hasMore} />
            {matched.length > PAGE_SIZE && (
              <p className="text-muted-foreground mt-3 text-center text-xs" aria-live="polite">
                {hasMore
                  ? t('symbols.loadingMore', { shown: visibleCount, total: matched.length })
                  : t('symbols.allShown', { total: matched.length })}
              </p>
            )}
          </>
        )}
      </CardContent>
    </Card>
  )
}
