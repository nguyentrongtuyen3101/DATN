import {
  CandlestickSeries,
  ColorType,
  CrosshairMode,
  HistogramSeries,
  LineSeries,
  LineStyle,
  createChart,
  type IChartApi,
  type ISeriesApi,
  type PriceFormat,
  type SeriesType,
  type LineData,
  type UTCTimestamp,
  type WhitespaceData,
} from 'lightweight-charts'
import { useEffect, useRef, type CSSProperties } from 'react'

import type { AssetType } from '@/features/symbols'
import { useLanguage } from '@/lib/i18n'
import { useTheme } from '@/lib/theme'
import { cn } from '@/lib/utils'

import { createCrosshairTimeFormatter, createTickMarkFormatter, toChartTime } from '../chart-time'
import { FORECAST_TIMEFRAMES } from '../forecast'
import { useLivePrice } from '../hooks'
import { formatPrice, priceDigits } from '../quote'
import type {
  Candle,
  IndicatorPoint,
  IndicatorType,
  LatestPrice,
  Prediction,
  Timeframe,
} from '../types'

export type IndicatorData = Partial<Record<IndicatorType, IndicatorPoint[]>>

type CandleChartProps = {
  ticker: string
  candles: Candle[]
  /** Chỉ báo đang bật -> dữ liệu (mảng rỗng khi đang tải). Bollinger vẽ đè lên giá, RSI / MACD có pane riêng. */
  indicators: IndicatorData
  assetType: AssetType
  timeframe: Timeframe
  /** Cập nhật nến cuối theo giá realtime (SSE). Mặc định bật. */
  live?: boolean
  /**
   * Dự đoán của mô hình (cũ + đang chờ tới hạn) vẽ đè lên giá: đường giá dự đoán tại từng thời điểm và khoảng
   * 80%. Chỉ vẽ ở khung 1m / 5m - thời điểm dự đoán là ranh giới nến 5 phút, khung lớn hơn sẽ lệch cột.
   */
  forecast?: Prediction[]
  className?: string
}

type ChartSeries = {
  candles: ISeriesApi<'Candlestick'>
  volume: ISeriesApi<'Histogram'>
  forecast: { mid: ISeriesApi<'Line'>; upper: ISeriesApi<'Line'>; lower: ISeriesApi<'Line'> }
  bb?: { upper: ISeriesApi<'Line'>; middle: ISeriesApi<'Line'>; lower: ISeriesApi<'Line'> }
  rsi?: ISeriesApi<'Line'>
  macd?: {
    macd: ISeriesApi<'Line'>
    signal: ISeriesApi<'Line'>
    histogram: ISeriesApi<'Histogram'>
  }
}

// Thứ tự pane phụ dưới biểu đồ giá
const PANE_INDICATORS: IndicatorType[] = ['rsi', 'macd']
const RSI_LEVELS = [70, 30]
const VOLUME_SCALE = 'volume'
const MAX_BAR_SPACING = 16

// Series phụ (chỉ báo) không hiện nhãn giá cuối / đường giá để trục giá đỡ rối
const quietLine = { lineWidth: 1, lastValueVisible: false, priceLineVisible: false } as const

/** Đọc màu từ CSS variables của theme hiện tại (sáng / tối) - biểu đồ vẽ bằng canvas nên không tự nhận CSS. */
function readPalette() {
  const css = getComputedStyle(document.documentElement)
  const v = (name: string) => css.getPropertyValue(name).trim()
  return {
    background: v('--card'),
    text: v('--muted-foreground'),
    grid: v('--border'),
    up: v('--up'),
    down: v('--down'),
    accent: v('--orange'),
    line: v('--foreground'),
    muted: v('--muted-foreground'),
  }
}

type Palette = ReturnType<typeof readPalette>

/** #rrggbb + độ trong suốt (0-1) -> #rrggbbaa; màu dạng khác giữ nguyên. */
function withAlpha(hex: string, alpha: number): string {
  if (!/^#[0-9a-f]{6}$/i.test(hex)) return hex
  return (
    hex +
    Math.round(alpha * 255)
      .toString(16)
      .padStart(2, '0')
  )
}

/** Định dạng giá trên trục theo loại tài sản (VND không lẻ, index 2 số lẻ, coin rẻ 6 số lẻ). */
function priceFormatFor(assetType: AssetType, sample: number, locale: string): PriceFormat {
  const digits = priceDigits(sample, assetType)
  return {
    type: 'custom',
    minMove: 10 ** -digits,
    formatter: (price: number) => formatPrice(price, assetType, locale),
  }
}

const TIMEFRAME_SECONDS: Record<Timeframe, number> = {
  '1m': 60,
  '5m': 300,
  '1h': 3600,
  '1d': 86400,
}

/** Nến đang cập nhật realtime (nến cuối trên biểu đồ). */
type LiveBar = {
  time: UTCTimestamp
  open: number
  high: number
  low: number
  close: number
  volume: number
}

/** Snapshot index gần nhất đã nhận; base = snapshot cuối của phút trước trong cùng ngày (null: chưa thấy). */
type IndexSnapshot = {
  ticker: string
  minute: number // giây, giờ VN (toChartTime), đầu phút
  price: number
  cumVolume: number
  base: { price: number; cumVolume: number } | null
}

/**
 * Index chỉ có 1 snapshot / phút, không OHLC, volume là lũy kế trong ngày -> đổi thành nến 1 phút như cổ phiếu,
 * khớp cách backend gộp nến: open = snapshot phút trước (cùng ngày), volume = phần lũy kế tăng thêm.
 * Vừa mở trang (chưa thấy snapshot phút trước) thì open = chính nó, chưa biết volume (null).
 * Trả về null nếu snapshot cũ hơn snapshot đã nhận.
 */
function indexTickToBar(prev: IndexSnapshot | null, tick: LatestPrice) {
  const shifted = toChartTime(tick.recordedAt)
  const minute = shifted - (shifted % 60)
  const same = prev?.ticker === tick.ticker ? prev : null
  if (same && minute < same.minute) return null

  let base: IndexSnapshot['base'] = null
  if (same && minute === same.minute) base = same.base
  else if (same && Math.floor(same.minute / 86_400) === Math.floor(minute / 86_400)) {
    base = { price: same.price, cumVolume: same.cumVolume }
  }

  const open = base?.price ?? tick.price
  return {
    snapshot: { ticker: tick.ticker, minute, price: tick.price, cumVolume: tick.volume, base },
    tick: {
      ...tick,
      open,
      high: Math.max(open, tick.price),
      low: Math.min(open, tick.price),
    },
    volume: base ? Math.max(0, tick.volume - base.cumVolume) : null,
  }
}

/**
 * Ghép 1 tick realtime (luôn là nến 1 phút, index đã đổi qua indexTickToBar) vào nến cuối. Thời điểm đã dịch
 * sang giờ VN (toChartTime) nên chia khung bằng phép chia lấy dư là đúng cả với nến ngày.
 * Trả về null nếu tick cũ hơn nến cuối.
 * volume: khối lượng của phút đó (null: chưa biết). Khung 1m thay hẳn; khung lớn hơn giữ nguyên tới lần tải lại
 * kế tiếp - cộng dồn từng tick sẽ tính trùng phần volume của phút đó đã nằm sẵn trong nến tải từ API.
 */
function mergeTick(
  prev: LiveBar | null,
  tick: LatestPrice,
  timeframe: Timeframe,
  volume: number | null,
): LiveBar | null {
  const shifted = toChartTime(tick.recordedAt)
  const time = (shifted - (shifted % TIMEFRAME_SECONDS[timeframe])) as UTCTimestamp
  const price = tick.price
  const high = tick.high ?? price
  const low = tick.low ?? price

  if (!prev || time > prev.time) {
    return { time, open: tick.open ?? price, high, low, close: price, volume: volume ?? 0 }
  }
  if (time < prev.time) return null

  return {
    time,
    open: prev.open,
    high: Math.max(prev.high, high),
    low: Math.min(prev.low, low),
    close: price,
    volume: timeframe === '1m' && volume != null ? volume : prev.volume,
  }
}

/**
 * Biểu đồ nến + khối lượng, kèm chỉ báo kỹ thuật (Bollinger trên biểu đồ giá, RSI / MACD ở pane riêng).
 * Biểu đồ được tạo lại khi đổi khung thời gian / bật tắt chỉ báo (bố cục pane thay đổi); dữ liệu làm mới
 * định kỳ chỉ cập nhật series nên người dùng không bị mất vị trí đang phóng to.
 */
export function CandleChart({
  ticker,
  candles,
  indicators,
  assetType,
  timeframe,
  live = true,
  forecast,
  className,
}: CandleChartProps) {
  const containerRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<IChartApi | null>(null)
  const seriesRef = useRef<ChartSeries | null>(null)
  const fittedRef = useRef(false)
  const liveBarRef = useRef<LiveBar | null>(null)
  const lastTickRef = useRef<LatestPrice | null>(null)
  const indexSnapshotRef = useRef<IndexSnapshot | null>(null)
  const { theme } = useTheme()
  const { intlLocale } = useLanguage()

  // Chuỗi thay vì mảng: object indicators đổi mỗi lần làm mới dữ liệu, nhưng tập chỉ báo bật thì không
  // -> effect tạo biểu đồ chỉ chạy lại khi bố cục thật sự đổi
  const enabledKey = Object.keys(indicators).sort().join(',')
  const layoutKey = `${timeframe}|${assetType}|${enabledKey}`
  // Mẫu giá để chọn số chữ số thập phân (chỉ cần khi đổi bố cục, không theo từng lần làm mới)
  const samplePrice = candles.at(-1)?.close ?? 0

  // 1. Tạo biểu đồ + series theo bố cục
  useEffect(() => {
    const container = containerRef.current
    if (!container) return
    const enabled = enabledKey ? (enabledKey.split(',') as IndicatorType[]) : []

    const chart = createChart(container, {
      autoSize: true,
      crosshair: { mode: CrosshairMode.Normal },
      rightPriceScale: { borderVisible: false },
      timeScale: {
        borderVisible: false,
        timeVisible: timeframe !== '1d',
        secondsVisible: false,
        // Ít nến (mã mới, khung lớn) thì fitContent kéo mỗi nến rộng cả khối -> giới hạn độ rộng nến
        maxBarSpacing: MAX_BAR_SPACING,
      },
    })

    const candleSeries = chart.addSeries(CandlestickSeries, { borderVisible: false }, 0)
    candleSeries.priceScale().applyOptions({ scaleMargins: { top: 0.06, bottom: 0.26 } })

    const volume = chart.addSeries(
      HistogramSeries,
      {
        priceScaleId: VOLUME_SCALE,
        priceFormat: { type: 'volume' },
        lastValueVisible: false,
        priceLineVisible: false,
      },
      0,
    )
    chart.priceScale(VOLUME_SCALE, 0).applyOptions({ scaleMargins: { top: 0.8, bottom: 0 } })

    const series: ChartSeries = {
      candles: candleSeries,
      volume,
      forecast: {
        mid: chart.addSeries(
          LineSeries,
          { ...quietLine, lineWidth: 2, lineStyle: LineStyle.Dashed, pointMarkersVisible: true },
          0,
        ),
        upper: chart.addSeries(LineSeries, { ...quietLine, lineStyle: LineStyle.Dotted }, 0),
        lower: chart.addSeries(LineSeries, { ...quietLine, lineStyle: LineStyle.Dotted }, 0),
      },
    }

    if (enabled.includes('bb')) {
      series.bb = {
        upper: chart.addSeries(LineSeries, { ...quietLine, lineStyle: LineStyle.Dashed }, 0),
        middle: chart.addSeries(LineSeries, quietLine, 0),
        lower: chart.addSeries(LineSeries, { ...quietLine, lineStyle: LineStyle.Dashed }, 0),
      }
    }

    let paneIndex = 1
    for (const type of PANE_INDICATORS.filter((t) => enabled.includes(t))) {
      if (type === 'rsi') {
        const rsi = chart.addSeries(
          LineSeries,
          { lineWidth: 1, priceLineVisible: false },
          paneIndex,
        )
        rsi.applyOptions({
          // RSI luôn trong 0-100 -> cố định trục để mức 70 / 30 không nhảy theo dữ liệu
          autoscaleInfoProvider: () => ({ priceRange: { minValue: 0, maxValue: 100 } }),
          priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
        })
        for (const level of RSI_LEVELS) {
          rsi.createPriceLine({
            price: level,
            lineWidth: 1,
            lineStyle: LineStyle.Dashed,
            axisLabelVisible: true,
            title: '',
          })
        }
        series.rsi = rsi
      } else {
        series.macd = {
          histogram: chart.addSeries(
            HistogramSeries,
            { lastValueVisible: false, priceLineVisible: false },
            paneIndex,
          ),
          macd: chart.addSeries(LineSeries, quietLine, paneIndex),
          signal: chart.addSeries(LineSeries, quietLine, paneIndex),
        }
      }
      paneIndex++
    }

    // Biểu đồ giá chiếm phần lớn chiều cao, mỗi pane chỉ báo 1 phần
    const panes = chart.panes()
    panes[0]?.setStretchFactor(3)
    panes.slice(1).forEach((pane) => pane.setStretchFactor(1))

    chartRef.current = chart
    seriesRef.current = series
    fittedRef.current = false

    return () => {
      chart.remove()
      chartRef.current = null
      seriesRef.current = null
    }
  }, [timeframe, enabledKey])

  // 2. Màu sắc + định dạng theo theme / ngôn ngữ (đổi theme không cần tạo lại biểu đồ)
  useEffect(() => {
    const chart = chartRef.current
    const series = seriesRef.current
    if (!chart || !series) return

    const p = readPalette()
    chart.applyOptions({
      layout: {
        background: { type: ColorType.Solid, color: p.background },
        textColor: p.text,
        fontFamily: getComputedStyle(document.body).fontFamily,
        panes: { separatorColor: p.grid, separatorHoverColor: withAlpha(p.accent, 0.3) },
      },
      grid: {
        vertLines: { color: withAlpha(p.grid, 0.6) },
        horzLines: { color: withAlpha(p.grid, 0.6) },
      },
      localization: {
        locale: intlLocale,
        timeFormatter: createCrosshairTimeFormatter(intlLocale, timeframe),
      },
      timeScale: { tickMarkFormatter: createTickMarkFormatter(intlLocale) },
    })

    series.candles.applyOptions({
      upColor: p.up,
      downColor: p.down,
      wickUpColor: p.up,
      wickDownColor: p.down,
      priceFormat: priceFormatFor(assetType, samplePrice, intlLocale),
    })
    applyIndicatorColors(series, p, assetType, samplePrice, intlLocale)
    const forecastFormat = priceFormatFor(assetType, samplePrice, intlLocale)
    series.forecast.mid.applyOptions({ color: p.accent, priceFormat: forecastFormat })
    for (const bound of [series.forecast.upper, series.forecast.lower]) {
      bound.applyOptions({ color: withAlpha(p.accent, 0.55), priceFormat: forecastFormat })
    }
    // Đổi màu khối lượng theo hướng nến cần dữ liệu -> làm ở effect 3
  }, [theme, intlLocale, layoutKey, assetType, timeframe, samplePrice])

  // 3. Dữ liệu
  useEffect(() => {
    const chart = chartRef.current
    const series = seriesRef.current
    if (!chart || !series) return

    const p = readPalette()
    series.candles.setData(
      candles.map((c) => ({
        time: toChartTime(c.time),
        open: c.open,
        high: c.high,
        low: c.low,
        close: c.close,
      })),
    )
    series.volume.setData(
      candles.map((c) => ({
        time: toChartTime(c.time),
        value: c.volume,
        color: withAlpha(c.close >= c.open ? p.up : p.down, 0.35),
      })),
    )

    setLine(series.bb?.upper, indicators.bb, 'upper')
    setLine(series.bb?.middle, indicators.bb, 'middle')
    setLine(series.bb?.lower, indicators.bb, 'lower')
    setLine(series.rsi, indicators.rsi, 'rsi')
    setLine(series.macd?.macd, indicators.macd, 'macd')
    setLine(series.macd?.signal, indicators.macd, 'signal')
    series.macd?.histogram.setData(
      (indicators.macd ?? []).map((pt) => {
        const value = pt.values.histogram
        if (value == null) return { time: toChartTime(pt.time) }
        return {
          time: toChartTime(pt.time),
          value,
          color: withAlpha(value >= 0 ? p.up : p.down, 0.6),
        }
      }),
    )

    // Nến tải từ API được gộp chậm tối đa ~30 giây so với giá realtime -> áp lại tick mới nhất đã nhận,
    // nếu không biểu đồ sẽ giật lùi về giá cũ mỗi lần tải lại
    const last = candles.at(-1)
    liveBarRef.current = last
      ? {
          time: toChartTime(last.time),
          open: last.open,
          high: last.high,
          low: last.low,
          close: last.close,
          volume: last.volume,
        }
      : null
    if (lastTickRef.current) applyTick(lastTickRef.current)

    // Chỉ căn vừa khung lần đầu có dữ liệu; các lần làm mới sau giữ nguyên vị trí người dùng đang xem
    if (!fittedRef.current && candles.length > 0) {
      chart.timeScale().fitContent()
      fittedRef.current = true
    }
    // applyTick chỉ đọc ref, không cần là dependency
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [candles, indicators, layoutKey, theme])

  // 4. Dự đoán vẽ đè (mỗi thời điểm 1 điểm, bản ghi mới nhất)
  useEffect(() => {
    const series = seriesRef.current
    if (!series) return
    const candleTimes = candles.map((c) => toChartTime(c.time))
    // Chỉ vẽ từ nến đầu tiên trở đi: điểm cũ hơn bị chèn vào ĐẦU trục thời gian, mà biểu đồ giữ khung nhìn theo
    // số thứ tự cột -> khung nhìn trượt lùi về quá khứ, phần lớn biểu đồ chỉ còn chấm dự đoán không có nến
    const firstCandle = candleTimes[0]
    const points =
      FORECAST_TIMEFRAMES.includes(timeframe) && firstCandle !== undefined
        ? forecastPoints(forecast ?? []).filter((pt) => pt.time >= firstCandle)
        : []
    const bounded = points.filter((pt) => pt.lower != null && pt.upper != null)
    series.forecast.mid.setData(withGaps(points, candleTimes, (pt) => pt.mid))
    series.forecast.upper.setData(withGaps(bounded, candleTimes, (pt) => pt.upper!))
    series.forecast.lower.setData(withGaps(bounded, candleTimes, (pt) => pt.lower!))
  }, [forecast, candles, timeframe, layoutKey])

  // 5. Giá realtime: cập nhật nến cuối (hoặc mở nến mới) ngay khi có tick, không vẽ lại cả biểu đồ
  function applyTick(tick: LatestPrice) {
    lastTickRef.current = tick
    const series = seriesRef.current
    let bar: { tick: LatestPrice; volume: number | null } | null = { tick, volume: tick.volume }
    if (assetType === 'index') {
      const converted = indexTickToBar(indexSnapshotRef.current, tick)
      if (converted) indexSnapshotRef.current = converted.snapshot
      bar = converted
    }
    const next = bar && mergeTick(liveBarRef.current, bar.tick, timeframe, bar.volume)
    if (!series || !next) return

    liveBarRef.current = next
    const { time, open, high, low, close, volume } = next
    series.candles.update({ time, open, high, low, close })
    const p = readPalette()
    series.volume.update({
      time,
      value: volume,
      color: withAlpha(close >= open ? p.up : p.down, 0.35),
    })
  }

  useLivePrice(ticker, applyTick, live)

  // Phần giá giữ nguyên chiều cao, mỗi pane chỉ báo (RSI / MACD) cộng thêm chiều cao riêng thay vì chia nhỏ
  const paneCount = PANE_INDICATORS.filter((type) => type in indicators).length
  return (
    <div
      ref={containerRef}
      style={{ '--chart-panes': paneCount } as CSSProperties}
      className={cn(
        'h-[calc(380px+var(--chart-panes)*130px)] w-full md:h-[calc(560px+var(--chart-panes)*170px)]',
        className,
      )}
    />
  )
}

/** Đổ dữ liệu 1 đường chỉ báo; giai đoạn warm-up (null) thành điểm trống để giữ thẳng hàng với nến. */
/** Dự đoán -> điểm vẽ: thời điểm dự đoán (giờ VN như nến) tăng dần, trùng thời điểm thì lấy bản cuối. */
function forecastPoints(predictions: Prediction[]) {
  const byTime = new Map<number, { mid: number; lower: number | null; upper: number | null }>()
  for (const p of predictions) {
    byTime.set(toChartTime(p.targetTime), {
      mid: p.predictedPrice,
      lower: p.lowerPrice,
      upper: p.upperPrice,
    })
  }
  return [...byTime.entries()]
    .sort(([a], [b]) => a - b)
    .map(([time, v]) => ({ time: time as UTCTimestamp, ...v }))
}

/** Hai dự đoán liền nhau cách nhau quá chừng này (giây) mà giữa đó vẫn có nến = mô hình đã ngừng dự đoán. */
const FORECAST_GAP_SECONDS = 15 * 60

/**
 * Điểm dự đoán -> dữ liệu đường, ngắt đường ở khoảng mô hình không dự đoán (backend / ML dừng) thay vì nối
 * thẳng 1 vệt dài qua nhiều giờ. Điểm ngắt đặt đúng thời điểm 1 cây nến có sẵn để không chèn thêm cột lạ vào
 * trục thời gian; không có nến ở giữa (nghỉ trưa, qua đêm của cổ phiếu) thì 2 điểm vốn sát nhau -> giữ nối.
 */
function withGaps<T extends { time: UTCTimestamp }>(
  points: T[],
  candleTimes: number[],
  value: (pt: T) => number,
): (LineData | WhitespaceData)[] {
  const out: (LineData | WhitespaceData)[] = []
  points.forEach((pt, i) => {
    const prev = points[i - 1]
    if (prev && pt.time - prev.time > FORECAST_GAP_SECONDS) {
      const breakAt = candleTimes.find((t) => t > prev.time && t < pt.time)
      if (breakAt !== undefined) out.push({ time: breakAt as UTCTimestamp })
    }
    out.push({ time: pt.time, value: value(pt) })
  })
  return out
}

function setLine(
  series: ISeriesApi<'Line'> | undefined,
  points: IndicatorPoint[] | undefined,
  key: string,
) {
  if (!series) return
  series.setData(
    (points ?? []).map((pt) => {
      const value = pt.values[key]
      return value == null ? { time: toChartTime(pt.time) } : { time: toChartTime(pt.time), value }
    }),
  )
}

function applyIndicatorColors(
  series: ChartSeries,
  p: Palette,
  assetType: AssetType,
  samplePrice: number,
  locale: string,
) {
  const priceFormat = priceFormatFor(assetType, samplePrice, locale)
  const recolor = (s: ISeriesApi<SeriesType> | undefined, color: string, withFormat = false) =>
    s?.applyOptions({ color, ...(withFormat ? { priceFormat } : {}) })

  recolor(series.bb?.upper, p.muted, true)
  recolor(series.bb?.middle, p.accent, true)
  recolor(series.bb?.lower, p.muted, true)
  recolor(series.rsi, p.accent)
  series.rsi?.priceLines().forEach((line) => line.applyOptions({ color: withAlpha(p.muted, 0.7) }))
  // MACD cùng đơn vị với giá -> cùng số chữ số thập phân (cổ phiếu VND không lẻ)
  recolor(series.macd?.macd, p.line, true)
  recolor(series.macd?.signal, p.accent, true)
  series.macd?.histogram.applyOptions({ priceFormat })
}
