import { Search } from 'lucide-react'
import { useDeferredValue, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import { LoadMoreTrigger } from '@/components/load-more-trigger'
import { EmptyState, ErrorState, LoadingState } from '@/components/page-state'
import { SectionHeading } from '@/components/section-heading'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  AiSignals,
  Anomalies,
  LiveQuoteTile,
  MarketStatus,
  TickerCard,
  TILE_GRID,
} from '@/features/market'
import {
  SymbolTable,
  useSymbols,
  useTopSymbols,
  type AssetType,
  type MarketSymbol,
} from '@/features/symbols'
import { useCurrentUser } from '@/features/auth'
import { useProfile } from '@/features/profile'
import { useWatchlist } from '@/features/watchlist'
import { cn } from '@/lib/utils'

// ~1800 cổ phiếu đã tải về trong 1 request; dựng hết 1 lần thì bảng nặng -> hiện dần theo cuộn
const PAGE_SIZE = 50

// Chỉ số hiện thành thẻ trên trang chủ (chỉ số chung của 3 sàn + VN30), theo thứ tự này.
// Đây là lựa chọn giao diện: danh mục đủ ~30 chỉ số lấy tự động từ SSI, xem ở tab "Chỉ số" của bảng mã.
const FEATURED_INDICES = ['VNINDEX', 'VN30', 'HNXIndex', 'HNXUpcomIndex']

// Số coin hiện thành thẻ: top theo khối lượng 24h (hệ thống lấy giá mọi cặp, trang chủ chỉ hiện top)
const TOP_CRYPTO = 10
// Số cổ phiếu nổi bật: top theo giá trị giao dịch phiên gần nhất
const TOP_STOCKS = 10

const ASSET_TYPES: AssetType[] = ['stock', 'crypto', 'index']

// Dải giá trực tiếp ở khối mở đầu: 2 chỉ số chính của sàn VN + 2 coin lớn nhất
const HERO_QUOTES: { ticker: string; label: string; assetType: AssetType }[] = [
  { ticker: 'VNINDEX', label: 'VN-Index', assetType: 'index' },
  { ticker: 'VN30', label: 'VN30', assetType: 'index' },
  { ticker: 'BTCUSDT', label: 'BTC / USDT', assetType: 'crypto' },
  { ticker: 'ETHUSDT', label: 'ETH / USDT', assetType: 'crypto' },
]

// Tab + từ khoá của bảng mã lưu trên URL (?tab=crypto&q=btc): vào chi tiết 1 mã rồi quay lại vẫn đúng tab
const parseAssetType = (value: string | null, fallback: AssetType): AssetType =>
  ASSET_TYPES.find((type) => type === value) ?? fallback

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
  const { hasRole, isLoading: authLoading } = useCurrentUser()
  // Người dùng chọn quan tâm tiền mã hoá (hồ sơ trên Entra) -> crypto lên đầu, bảng mã mở sẵn tab Crypto
  const profile = useProfile(hasRole('user'))
  const cryptoFirst = profile.data?.investmentMarket === 'crypto'
  // Số thứ tự section ("01", "02"...) đánh theo đúng thứ tự hiển thị (crypto có thể lên đầu)
  const order = cryptoFirst
    ? ['signals', 'anomalies', 'crypto', 'index', 'topStocks', 'browser']
    : ['signals', 'anomalies', 'index', 'topStocks', 'crypto', 'browser']
  const indexOf = (key: string) => order.indexOf(key) + 1
  const cryptoSection = (
    <TickerSection
      index={indexOf('crypto')}
      title={t('market.sections.crypto')}
      assetType="crypto"
      gridClassName="lg:grid-cols-5"
    />
  )

  return (
    <div className="space-y-12">
      <MarketHero />
      <WatchlistSection />
      <section className="space-y-4">
        <SectionHeading
          index={indexOf('signals')}
          title={t('market.signals.title')}
          aside={t('market.signals.hint')}
        />
        <AiSignals
          canView={hasRole('user')}
          authLoading={authLoading}
          appetite={profile.data?.riskAppetite || null}
        />
      </section>
      <section className="space-y-4">
        <SectionHeading
          index={indexOf('anomalies')}
          title={t('market.anomalies.title')}
          aside={t('market.anomalies.hint')}
        />
        <Anomalies />
      </section>
      {cryptoFirst && cryptoSection}
      <TickerSection
        index={indexOf('index')}
        title={t('market.sections.index')}
        assetType="index"
        featured={FEATURED_INDICES}
        gridClassName="lg:grid-cols-4"
      />
      <TopStocksSection index={indexOf('topStocks')} />
      {!cryptoFirst && cryptoSection}
      <SymbolBrowser index={indexOf('browser')} defaultTab={cryptoFirst ? 'crypto' : 'stock'} />
    </div>
  )
}

/**
 * Khối mở đầu trang: dải cam gọn (tiêu đề + trạng thái phiên) và dải giá trực tiếp của các chỉ số / coin chính,
 * cập nhật realtime - nhìn là biết ngay thị trường đang lên hay xuống.
 */
function MarketHero() {
  const { t } = useTranslation()
  return (
    <section className="overflow-hidden rounded-sm">
      <div className="bg-orange text-ink flex flex-col gap-4 px-6 pt-6 pb-7 sm:flex-row sm:items-end sm:justify-between sm:px-8">
        <div className="min-w-0">
          <p className="text-[11px] font-semibold tracking-[0.18em] uppercase">
            {t('market.overview.eyebrow')}
          </p>
          <h1 className="display mt-4 text-[clamp(2.4rem,5vw,4.25rem)]">
            {t('market.overview.title')}
          </h1>
          <p className="mt-1 text-sm font-medium opacity-80">{t('market.overview.subtitle')}</p>
        </div>
        <MarketStatus className="border-ink/20 bg-ink shrink-0 text-[#f2efe9]" />
      </div>
      <div className="bg-ink grid grid-cols-2 divide-white/10 lg:grid-cols-4 lg:divide-x">
        {HERO_QUOTES.map((q, i) => (
          <LiveQuoteTile
            key={q.ticker}
            ticker={q.ticker}
            label={q.label}
            assetType={q.assetType}
            className={cn(
              'border-white/10',
              i % 2 === 1 && 'border-l lg:border-l-0',
              i >= 2 && 'border-t lg:border-t-0',
            )}
          />
        ))}
      </div>
    </section>
  )
}

function TickerSection({
  index,
  title,
  assetType,
  featured,
  gridClassName,
}: {
  index: number
  title: string
  assetType: AssetType
  featured?: string[]
  gridClassName: string
}) {
  const { data = [], isPending, error } = useSymbols({ assetType })
  const symbols = useMemo(() => pickTickers(data, featured), [data, featured])

  return (
    <section className="space-y-4">
      <SectionHeading index={index} title={title} />
      {error ? (
        <ErrorState error={error} />
      ) : (
        <div className={cn(TILE_GRID, 'grid-cols-2', gridClassName)}>
          {isPending
            ? Array.from({ length: featured?.length ?? TOP_CRYPTO }, (_, i) => (
                <Skeleton key={i} className="h-[196px] rounded-none border-r border-b" />
              ))
            : symbols.map((s, i) => (
                <TickerCard
                  index={i + 1}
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

/** Cổ phiếu có giá trị giao dịch lớn nhất phiên gần nhất; chưa có dữ liệu phiên nào thì ẩn mục này. */
function TopStocksSection({ index }: { index: number }) {
  const { t } = useTranslation()
  const { data = [], isPending, error } = useTopSymbols('stock', TOP_STOCKS)
  if (!isPending && !error && data.length === 0) return null

  return (
    <section className="space-y-4">
      <SectionHeading
        index={index}
        title={t('market.sections.topStocks')}
        aside={t('market.sections.topStocksHint')}
      />
      {error ? (
        <ErrorState error={error} />
      ) : (
        <div className={cn(TILE_GRID, 'grid-cols-2 lg:grid-cols-5')}>
          {isPending
            ? Array.from({ length: TOP_STOCKS }, (_, i) => (
                <Skeleton key={i} className="h-[196px] rounded-none border-r border-b" />
              ))
            : data.map((s, i) => (
                <TickerCard
                  index={i + 1}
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

/** Mã yêu thích của người dùng đã đăng nhập; Guest hoặc danh sách rỗng thì không hiện mục này. */
function WatchlistSection() {
  const { t } = useTranslation()
  const { data: watchlist = [] } = useWatchlist()
  if (watchlist.length === 0) return null

  return (
    <section className="space-y-4">
      <SectionHeading title={t('market.sections.watchlist')} />
      <div className={cn(TILE_GRID, 'grid-cols-2 lg:grid-cols-5')}>
        {watchlist.map((s, i) => (
          <TickerCard
            index={i + 1}
            key={s.ticker}
            ticker={s.ticker}
            name={s.name}
            assetType={s.assetType}
            exchange={s.exchange}
          />
        ))}
      </div>
    </section>
  )
}

function SymbolBrowser({ index: order, defaultTab }: { index: number; defaultTab: AssetType }) {
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()
  const assetType = parseAssetType(searchParams.get('tab'), defaultTab)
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
          <p className="eyebrow flex items-center gap-2">
            <span aria-hidden="true" className="bg-orange inline-block size-1.5" />
            {String(order).padStart(2, '0')}
          </p>
          <span className="display mt-1 block text-3xl sm:text-4xl">
            {t('symbols.title')}
            {!isPending && (
              <span className="text-muted-foreground ml-3 font-sans text-base font-normal normal-case">
                {matched.length}
              </span>
            )}
          </span>
        </CardTitle>
        <div className="flex flex-col gap-2 sm:flex-row">
          <Tabs
            value={assetType}
            onValueChange={(v) => updateParams({ tab: v === defaultTab ? '' : v })}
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
