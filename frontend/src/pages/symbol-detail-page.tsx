import { AlertTriangle, ArrowLeft, Lightbulb, LogIn } from 'lucide-react'
import type { MouseEvent, ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router'

import { EmptyState, ErrorState, LoadingState } from '@/components/page-state'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useCurrentUser } from '@/features/auth'
import {
  CandleChart,
  PredictionCard,
  PriceChange,
  RiskCard,
  computeChange,
  forecastFromFor,
  formatPrice,
  formatTime,
  formatVolume,
  mergeSessionWithQuote,
  useCandles,
  useIndicator,
  useLatestPrice,
  usePredictions,
  type IndicatorData,
  type IndicatorType,
  type Timeframe,
} from '@/features/market'
import { SymbolLogo, useSymbols, type MarketSymbol } from '@/features/symbols'
import { useProfile } from '@/features/profile'
import { WatchlistButton } from '@/features/watchlist'
import { login } from '@/lib/auth'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

const TIMEFRAMES: Timeframe[] = ['1m', '5m', '1h', '1d']
const DEFAULT_TIMEFRAME: Timeframe = '5m'
const INDICATORS: IndicatorType[] = ['bb', 'rsi', 'macd']
// Số nến hiển thị (backend tối đa 1000); chỉ báo lấy cùng số điểm để thẳng hàng với nến
const CANDLE_LIMIT = 300
const EMPTY = '—'

// Khung thời gian + chỉ báo lưu trên URL (?tf=1h&ind=rsi,macd) -> tải lại / chia sẻ link vẫn giữ nguyên
const parseTimeframe = (value: string | null): Timeframe =>
  TIMEFRAMES.find((tf) => tf === value) ?? DEFAULT_TIMEFRAME
const parseIndicators = (value: string | null): IndicatorType[] =>
  INDICATORS.filter((type) => value?.split(',').includes(type))

export function SymbolDetailPage() {
  const { t } = useTranslation()
  const { ticker = '' } = useParams()
  // Danh sách mã đã được cache từ trang chủ (~1800 dòng) -> tra thông tin mã tại chỗ
  const { data: symbols, isPending, error } = useSymbols()

  if (isPending) return <LoadingState />
  if (error) return <ErrorState error={error} />

  const symbol = symbols.find((s) => s.ticker === ticker)
  if (!symbol) {
    return (
      <div className="py-16 text-center">
        <h1 className="display text-4xl">{t('market.detail.notFound.title', { ticker })}</h1>
        <p className="text-muted-foreground mt-2">{t('market.detail.notFound.description')}</p>
        <Button asChild className="mt-6">
          <Link to="/">{t('market.detail.back')}</Link>
        </Button>
      </div>
    )
  }

  return <SymbolDetail symbol={symbol} />
}

function SymbolDetail({ symbol }: { symbol: MarketSymbol }) {
  const { t } = useTranslation()
  const { isLoading: authLoading, hasRole } = useCurrentUser()
  // Hồ sơ trên Entra: người mới bắt đầu thấy giải thích biểu đồ / chỉ báo / dự đoán
  const profile = useProfile(hasRole('user'))
  const beginner = profile.data?.investmentExperience === 'beginner'
  const location = useLocation()
  const navigate = useNavigate()

  // Quay lại đúng trang trước (giữ tab / tìm kiếm / vị trí cuộn của trang chủ) thay vì mở trang chủ mới;
  // vào thẳng bằng link (không có trang trước trong app) thì về trang chủ như thường
  const goBack = (event: MouseEvent<HTMLAnchorElement>) => {
    const newTab = event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey
    if (newTab || location.key === 'default') return
    event.preventDefault()
    void navigate(-1)
  }

  return (
    <div className="space-y-6">
      <Button asChild variant="ghost" size="sm" className="-ml-2">
        <Link to="/" onClick={goBack}>
          <ArrowLeft />
          {t('market.detail.back')}
        </Link>
      </Button>

      <QuoteHeader symbol={symbol} />
      {/* Khẩu vị rủi ro thấp (hồ sơ) mà xem tiền mã hoá -> nhắc mức biến động */}
      {profile.data?.riskAppetite === 'low' && symbol.assetType === 'crypto' && (
        <Alert>
          <AlertTriangle />
          <AlertDescription>{t('market.help.cryptoRisk')}</AlertDescription>
        </Alert>
      )}
      <ChartCard symbol={symbol} beginner={beginner} />
      {/* Dự đoán dành cho người dùng đã đăng nhập (backend: role user), giống chỉ báo kỹ thuật */}
      <PredictionCard
        ticker={symbol.ticker}
        assetType={symbol.assetType}
        canView={hasRole('user')}
        authLoading={authLoading}
        showHelp={beginner}
      />
      <RiskCard
        ticker={symbol.ticker}
        appetite={profile.data?.riskAppetite || null}
        showHelp={beginner}
      />
    </div>
  )
}

function QuoteHeader({ symbol }: { symbol: MarketSymbol }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const price = useLatestPrice(symbol.ticker)
  const daily = useCandles(symbol.ticker, '1d', 2)

  const quote = price.data
  const change = quote && daily.data ? computeChange(quote.price, daily.data) : null
  // Số liệu phiên lấy từ nến ngày gần nhất (giá mở cửa / cao / thấp của cả phiên, không phải của nến cuối);
  // cao / thấp cập nhật theo giá realtime, khối lượng theo lần tải lại nến ngày
  const session = mergeSessionWithQuote(daily.data?.at(-1), quote)
  const fmt = (value: number) => formatPrice(value, symbol.assetType, intlLocale)

  return (
    <div className="flex flex-col gap-5 lg:flex-row lg:items-end lg:justify-between">
      <div className="space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <SymbolLogo
            ticker={symbol.ticker}
            assetType={symbol.assetType}
            exchange={symbol.exchange}
            size="lg"
            className="mr-1"
          />
          <h1 className="display text-4xl sm:text-5xl">{symbol.ticker}</h1>
          <Badge variant="outline">{symbol.exchange}</Badge>
          <Badge variant="secondary">{t(`symbols.assetType.${symbol.assetType}`)}</Badge>
          <div className="ml-1">
            <WatchlistButton symbol={symbol} />
          </div>
        </div>
        {symbol.name !== symbol.ticker && <p className="text-muted-foreground">{symbol.name}</p>}

        <div className="flex flex-wrap items-baseline gap-3 pt-1">
          {price.isPending ? (
            <Skeleton className="h-9 w-40" />
          ) : (
            <span className={cn('display text-5xl sm:text-6xl', !quote && 'text-muted-foreground')}>
              {quote ? fmt(quote.price) : EMPTY}
            </span>
          )}
          {quote && <PriceChange change={change} />}
          <span className="text-muted-foreground text-xs">
            {price.error
              ? t('market.card.loadFailed')
              : quote
                ? t('market.card.updatedAt', { time: formatTime(quote.recordedAt, intlLocale) })
                : !price.isPending && t('market.card.noData')}
          </span>
        </div>
      </div>

      <dl className="grid grid-cols-2 gap-x-8 gap-y-4 text-sm sm:grid-cols-4">
        <Stat label={t('market.detail.stats.open')}>{session ? fmt(session.open) : EMPTY}</Stat>
        <Stat label={t('market.detail.stats.high')}>{session ? fmt(session.high) : EMPTY}</Stat>
        <Stat label={t('market.detail.stats.low')}>{session ? fmt(session.low) : EMPTY}</Stat>
        <Stat label={t('market.detail.stats.volume')}>
          {session ? formatVolume(session.volume, intlLocale) : EMPTY}
        </Stat>
      </dl>
    </div>
  )
}

function Stat({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div>
      <dt className="text-muted-foreground text-[11px] font-semibold tracking-[0.14em] uppercase">
        {label}
      </dt>
      <dd className="display mt-1 text-2xl">{children}</dd>
    </div>
  )
}

function ChartCard({ symbol, beginner }: { symbol: MarketSymbol; beginner: boolean }) {
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()
  const { isAuthenticated, isLoading: authLoading, hasRole } = useCurrentUser()

  const timeframe = parseTimeframe(searchParams.get('tf'))
  const selected = parseIndicators(searchParams.get('ind'))
  // Chỉ báo dành cho User trở lên (backend cũng chặn); Guest chỉ xem nến
  const canUseIndicators = hasRole('user')

  const candles = useCandles(symbol.ticker, timeframe, CANDLE_LIMIT)
  // Dự đoán vẽ đè lên biểu đồ: lấy đủ khoảng các nến đang hiện (cổ phiếu sáng thứ Hai vẫn thấy dự đoán thứ Sáu);
  // khung không vẽ dự đoán thì không tải
  const forecastFrom = forecastFromFor(timeframe, candles.data)
  const predictions = usePredictions(
    symbol.ticker,
    canUseIndicators && forecastFrom !== null,
    forecastFrom ? { from: forecastFrom } : undefined,
  )
  // Số lần gọi hook cố định; chỉ báo nào chưa bật thì query không chạy
  const queries = {
    bb: useIndicator(
      symbol.ticker,
      'bb',
      timeframe,
      CANDLE_LIMIT,
      canUseIndicators && selected.includes('bb'),
    ),
    rsi: useIndicator(
      symbol.ticker,
      'rsi',
      timeframe,
      CANDLE_LIMIT,
      canUseIndicators && selected.includes('rsi'),
    ),
    macd: useIndicator(
      symbol.ticker,
      'macd',
      timeframe,
      CANDLE_LIMIT,
      canUseIndicators && selected.includes('macd'),
    ),
  }

  const active = canUseIndicators ? selected : []
  const indicatorData: IndicatorData = Object.fromEntries(
    active.map((type) => [type, queries[type].data ?? []]),
  )
  const failed = active.filter((type) => queries[type].error)

  const updateParams = (changes: Record<string, string | null>) =>
    setSearchParams(
      (prev) => {
        const next = new URLSearchParams(prev)
        for (const [key, value] of Object.entries(changes)) {
          if (value) next.set(key, value)
          else next.delete(key)
        }
        return next
      },
      { replace: true },
    )

  const toggleIndicator = (type: IndicatorType) => {
    const next = selected.includes(type) ? selected.filter((s) => s !== type) : [...selected, type]
    updateParams({ ind: next.length ? INDICATORS.filter((i) => next.includes(i)).join(',') : null })
  }

  return (
    <Card>
      <CardHeader className="flex flex-col gap-3 lg:flex-row lg:items-center lg:justify-between">
        <CardTitle>{t('market.detail.chart')}</CardTitle>
        <div className="flex flex-col gap-2 sm:flex-row sm:items-center">
          <Tabs
            value={timeframe}
            onValueChange={(value) =>
              updateParams({ tf: value === DEFAULT_TIMEFRAME ? null : value })
            }
          >
            <TabsList aria-label={t('market.detail.timeframe')}>
              {TIMEFRAMES.map((tf) => (
                <TabsTrigger key={tf} value={tf} title={t(`market.detail.timeframes.${tf}`)}>
                  {tf}
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>

          {canUseIndicators ? (
            <div
              className="flex flex-wrap gap-1"
              role="group"
              aria-label={t('market.detail.indicators')}
            >
              {INDICATORS.map((type) => (
                <Button
                  key={type}
                  size="sm"
                  variant={selected.includes(type) ? 'secondary' : 'ghost'}
                  aria-pressed={selected.includes(type)}
                  className={cn(selected.includes(type) && 'text-foreground bg-accent')}
                  onClick={() => toggleIndicator(type)}
                >
                  {t(`market.detail.indicator.${type}`)}
                </Button>
              ))}
            </div>
          ) : (
            !isAuthenticated &&
            !authLoading && (
              <Button size="sm" variant="outline" onClick={() => void login()}>
                <LogIn />
                {t('market.detail.indicatorsLogin')}
              </Button>
            )
          )}
        </div>
      </CardHeader>

      <CardContent className="space-y-3">
        {failed.length > 0 && (
          <Alert variant="destructive">
            <AlertDescription>
              {t('market.detail.indicatorFailed', {
                name: failed.map((type) => t(`market.detail.indicator.${type}`)).join(', '),
              })}
            </AlertDescription>
          </Alert>
        )}

        {candles.isPending ? (
          <Skeleton className="h-[460px] w-full" />
        ) : candles.error ? (
          <ErrorState error={candles.error} title={t('market.detail.chartFailed')} />
        ) : candles.data.length === 0 ? (
          <EmptyState>
            {t(symbol.tracked ? 'market.detail.noCandles' : 'market.detail.notTracked')}
          </EmptyState>
        ) : (
          // key theo mã: đổi mã thì tạo biểu đồ mới (căn lại khung nhìn cho dữ liệu mới)
          <CandleChart
            key={symbol.ticker}
            ticker={symbol.ticker}
            candles={candles.data}
            indicators={indicatorData}
            assetType={symbol.assetType}
            timeframe={timeframe}
            // Mã không theo dõi không có giá realtime -> khỏi chiếm chỗ trong luồng SSE
            live={symbol.tracked}
            forecast={predictions.data}
          />
        )}

        {beginner && (
          // Người mới bắt đầu: giải thích cách đọc nến + các chỉ báo đang bật
          <div className="bg-muted/50 text-muted-foreground space-y-1.5 rounded-lg p-3 text-xs">
            <p className="text-foreground flex items-center gap-1.5 font-medium">
              <Lightbulb className="text-brand size-3.5" />
              {t('market.help.title')}
            </p>
            <p>{t('market.help.candles')}</p>
            {active.map((type) => (
              <p key={type}>{t(`market.help.${type}`)}</p>
            ))}
          </div>
        )}
      </CardContent>
    </Card>
  )
}
