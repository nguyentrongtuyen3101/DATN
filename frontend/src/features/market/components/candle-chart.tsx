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
  type UTCTimestamp,
} from 'lightweight-charts'
import { useEffect, useRef, type CSSProperties } from 'react'

import type { AssetType } from '@/features/symbols'
import { useLanguage } from '@/lib/i18n'
import { useTheme } from '@/lib/theme'
import { cn } from '@/lib/utils'

import { createCrosshairTimeFormatter, createTickMarkFormatter, toChartTime } from '../chart-time'
import { useLivePrice } from '../hooks'
import { formatPrice, priceDigits } from '../quote'
import type { Candle, IndicatorPoint, IndicatorType, LatestPrice, Timeframe } from '../types'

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
  className?: string
}

type ChartSeries = {
  candles: ISeriesApi<'Candlestick'>
  volume: ISeriesApi<'Histogram'>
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

/**
 * Ghép 1 tick realtime vào nến cuối. Tick luôn là nến 1 phút (index: snapshot đầu phút), thời điểm đã
 * dịch sang giờ VN (toChartTime) nên chia khung bằng phép chia lấy dư là đúng cả với nến ngày.
 * Trả về null nếu tick cũ hơn nến cuối.
 * Khối lượng: khung 1m thay hẳn (volume nến 1 phút là số lũy kế của phút đó); index lấy lớn nhất (lũy kế
 * trong ngày); khung lớn hơn của cổ phiếu / crypto giữ nguyên tới lần tải lại kế tiếp - cộng dồn từng tick
 * sẽ tính trùng phần volume của phút đó đã nằm sẵn trong nến tải từ API.
 */
function mergeTick(
  prev: LiveBar | null,
  tick: LatestPrice,
  timeframe: Timeframe,
  assetType: AssetType,
): LiveBar | null {
  const shifted = toChartTime(tick.recordedAt)
  const time = (shifted - (shifted % TIMEFRAME_SECONDS[timeframe])) as UTCTimestamp
  const price = tick.price
  const high = tick.high ?? price
  const low = tick.low ?? price

  if (!prev || time > prev.time) {
    return { time, open: tick.open ?? price, high, low, close: price, volume: tick.volume }
  }
  if (time < prev.time) return null

  let volume = prev.volume
  if (assetType === 'index') volume = Math.max(prev.volume, tick.volume)
  else if (timeframe === '1m') volume = tick.volume

  return {
    time,
    open: prev.open,
    high: Math.max(prev.high, high),
    low: Math.min(prev.low, low),
    close: price,
    volume,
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
  className,
}: CandleChartProps) {
  const containerRef = useRef<HTMLDivElement>(null)
  const chartRef = useRef<IChartApi | null>(null)
  const seriesRef = useRef<ChartSeries | null>(null)
  const fittedRef = useRef(false)
  const liveBarRef = useRef<LiveBar | null>(null)
  const lastTickRef = useRef<LatestPrice | null>(null)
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

    const series: ChartSeries = { candles: candleSeries, volume }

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

  // 4. Giá realtime: cập nhật nến cuối (hoặc mở nến mới) ngay khi có tick, không vẽ lại cả biểu đồ
  function applyTick(tick: LatestPrice) {
    lastTickRef.current = tick
    const series = seriesRef.current
    const next = mergeTick(liveBarRef.current, tick, timeframe, assetType)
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
