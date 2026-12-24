import { AlertTriangle, Check, CheckCircle2, Copy, Info, XCircle } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState, LoadingState } from '@/components/page-state'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { timeAgo } from '../format'
import { useMLStatus } from '../hooks'
import { buildMLReport, copyText } from '../ml-report'
import type {
  MLAsset,
  MLAssetStatus,
  MLHealth,
  MLModel,
  MLRun,
  MLStatus,
  MLWarning,
} from '../types'

/** Hàm dịch nhận khoá động (mã cảnh báo / tên đặc trưng do backend trả về). */
type DynamicT = (key: string, options?: Record<string, unknown>) => string

const HEALTH_STYLE: Record<MLHealth, { dot: string; badge: string }> = {
  good: { dot: 'bg-up', badge: 'bg-up/15 text-up' },
  info: { dot: 'bg-chart-4', badge: 'bg-chart-4/15 text-chart-4' },
  warning: { dot: 'bg-orange', badge: 'bg-orange/15 text-brand' },
  critical: { dot: 'bg-down', badge: 'bg-down/15 text-down' },
}
const RUN_STYLE: Record<MLRun['status'], string> = {
  promoted: 'bg-up/15 text-up',
  kept_old: 'bg-muted text-muted-foreground',
  not_enough_data: 'bg-orange/15 text-brand',
  failed: 'bg-down/15 text-down',
}
const CALENDAR_FEATURES = new Set(['tod_sin', 'tod_cos', 'dow'])
// Tham số cảnh báo dạng tỉ lệ (hiện %) / thời điểm (hiện "x phút trước")
const RATIO_PARAMS = new Set(['dirAcc', 'baseline', 'coverage', 'share', 'min', 'max', 'target'])
const TIME_PARAMS = new Set(['at', 'trainedAt', 'lastAt'])

/** Tab "Mô hình AI" trang quản trị: tình trạng, cảnh báo, lịch sử train của 3 mô hình dự đoán. */
export function MLMonitorPanel() {
  const { t } = useTranslation()
  const status = useMLStatus()
  const [asset, setAsset] = useState<MLAsset>('crypto')

  if (status.isPending) return <LoadingState />
  if (status.error) return <ErrorState error={status.error} />
  const selected = status.data.assets.find((a) => a.asset === asset) ?? status.data.assets[0]

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-muted-foreground text-xs">{t('admin.ml.refreshNote')}</p>
        <CopyReportButton status={status.data} />
      </div>
      {status.data.serviceError && (
        <Alert variant="destructive">
          <XCircle />
          <AlertDescription>
            {t('admin.ml.serviceDown', { error: status.data.serviceError })}
          </AlertDescription>
        </Alert>
      )}

      <Tabs value={asset} onValueChange={(v) => setAsset(v as MLAsset)}>
        <TabsList>
          {status.data.assets.map((a) => (
            <TabsTrigger key={a.asset} value={a.asset}>
              <span className={cn('size-2 rounded-full', HEALTH_STYLE[a.health].dot)} />
              {t(`symbols.assetType.${a.asset}`)}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>

      {selected && <AssetView status={selected} />}
    </div>
  )
}

/** Copy báo cáo chữ của cả 3 mô hình (để gửi đi thay cho chụp màn hình). */
function CopyReportButton({ status }: { status: MLStatus }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle')

  const copy = async () => {
    const ok = await copyText(buildMLReport(status, t, intlLocale))
    setState(ok ? 'copied' : 'failed')
    setTimeout(() => setState('idle'), 2000)
  }

  return (
    <Button size="sm" variant="outline" onClick={() => void copy()}>
      {state === 'copied' ? <Check className="text-up" /> : <Copy />}
      {t(
        state === 'copied'
          ? 'admin.ml.copied'
          : state === 'failed'
            ? 'admin.ml.copyFailed'
            : 'admin.ml.copy',
      )}
    </Button>
  )
}

function AssetView({ status }: { status: MLAssetStatus }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const m = status.model

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <p className="display text-3xl">{t(`symbols.assetType.${status.asset}`)}</p>
          <p className="text-muted-foreground text-sm">
            {m
              ? `${m.modelName} · ${t('admin.ml.trainedAt', { time: timeAgo(m.trainedAt, intlLocale) })} · ${t('admin.ml.horizon', { horizon: m.horizon, timeframe: m.timeframe })}`
              : t('admin.ml.noModel')}
          </p>
        </div>
        <HealthBadge health={status.health} />
      </div>

      <WarningsCard warnings={status.warnings} />
      {m && <MetricTiles model={m} />}

      <div className="grid gap-4 lg:grid-cols-2">
        <DataCard status={status} />
        {m && <FeaturesCard model={m} />}
      </div>

      {m && m.folds.length > 0 && <FoldsCard model={m} />}
      <RunsCard runs={status.runs} />
    </div>
  )
}

function HealthBadge({ health }: { health: MLHealth }) {
  const { t } = useTranslation()
  return (
    <span
      className={cn(
        'rounded-sm px-2.5 py-1 text-[11px] font-semibold tracking-[0.12em] uppercase',
        HEALTH_STYLE[health].badge,
      )}
    >
      {t(`admin.ml.health.${health}`)}
    </span>
  )
}

function WarningsCard({ warnings }: { warnings: MLWarning[] }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const tr = t as unknown as DynamicT

  // Tham số -> chuỗi hiển thị: tỉ lệ thành %, thời điểm thành "x phút trước"
  const formatParams = (params: MLWarning['params']) => {
    const out: Record<string, string> = { lastAt: t('admin.ml.never') }
    for (const [key, value] of Object.entries(params)) {
      if (RATIO_PARAMS.has(key) && typeof value === 'number') out[key] = percent(value, intlLocale)
      else if (TIME_PARAMS.has(key) && typeof value === 'string')
        out[key] = timeAgo(value, intlLocale)
      else if (key === 'skill' && typeof value === 'number') out[key] = value.toFixed(4)
      else if (key === 'days' && typeof value === 'number')
        out[key] = new Intl.NumberFormat(intlLocale, { maximumFractionDigits: 1 }).format(value)
      else out[key] = String(value)
    }
    return out
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('admin.ml.warnings')}</CardTitle>
      </CardHeader>
      <CardContent>
        {warnings.length === 0 ? (
          <p className="text-up flex items-center gap-2 text-sm font-medium">
            <CheckCircle2 className="size-4" />
            {t('admin.ml.noWarnings')}
          </p>
        ) : (
          <ul className="space-y-2.5">
            {warnings.map((w) => {
              const Icon =
                w.level === 'critical' ? XCircle : w.level === 'warning' ? AlertTriangle : Info
              return (
                <li key={w.code} className="flex items-start gap-2.5 text-sm">
                  <Icon
                    className={cn(
                      'mt-0.5 size-4 shrink-0',
                      w.level === 'critical' && 'text-down',
                      w.level === 'warning' && 'text-brand',
                      w.level === 'info' && 'text-chart-4',
                    )}
                  />
                  <span>
                    {tr(`admin.ml.warning.${w.code}`, {
                      ...formatParams(w.params),
                      defaultValue: w.code,
                    })}
                  </span>
                </li>
              )
            })}
          </ul>
        )}
      </CardContent>
    </Card>
  )
}

function MetricTiles({ model: m }: { model: MLModel }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  // Màu theo ngưỡng của backend (ml_monitor.go): xanh = ổn, cam = cần chú ý, đỏ = kém
  const tiles = [
    {
      label: t('admin.ml.metrics.dirAcc'),
      hint:
        m.dirBaseline != null
          ? t('admin.ml.metrics.dirAccBaselineHint', {
              baseline: percent(m.dirBaseline, intlLocale),
            })
          : t('admin.ml.metrics.dirAccHint'),
      value: m.dirAcc != null ? percent(m.dirAcc, intlLocale) : '—',
      // Cam cả khi không hơn cách đoán theo chiều hay gặp lúc train 1 điểm (MinDirEdge của backend)
      tone:
        m.dirAcc == null
          ? null
          : m.dirAcc < 0.5
            ? 'bad'
            : m.dirAcc < 0.52 || (m.dirBaseline != null && m.dirAcc - m.dirBaseline < 0.01)
              ? 'warn'
              : 'ok',
    },
    {
      label: t('admin.ml.metrics.skill'),
      hint: t('admin.ml.metrics.skillHint'),
      value: m.skill != null ? `${m.skill > 0 ? '+' : ''}${m.skill.toFixed(4)}` : '—',
      tone: m.skill == null ? null : m.skill <= 0 ? 'warn' : 'ok',
    },
    {
      label: t('admin.ml.metrics.coverage'),
      hint: t('admin.ml.metrics.coverageHint'),
      value: m.coverage != null ? percent(m.coverage, intlLocale) : '—',
      tone: m.coverage == null ? null : m.coverage < 0.7 || m.coverage > 0.9 ? 'warn' : 'ok',
    },
    {
      label: t('admin.ml.metrics.corr'),
      hint: t('admin.ml.metrics.corrHint'),
      value: m.corr != null ? m.corr.toFixed(3) : '—',
      tone: null,
    },
  ] as const

  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      {tiles.map((tile) => (
        <Card key={tile.label} size="sm" className="gap-1 px-4">
          <p className="text-muted-foreground text-[11px] font-semibold tracking-[0.12em] uppercase">
            {tile.label}
          </p>
          <p
            className={cn(
              'display text-4xl',
              tile.tone === 'ok' && 'text-up',
              tile.tone === 'warn' && 'text-brand',
              tile.tone === 'bad' && 'text-down',
            )}
          >
            {tile.value}
          </p>
          <p className="text-muted-foreground text-xs">{tile.hint}</p>
        </Card>
      ))}
    </div>
  )
}

function DataCard({ status }: { status: MLAssetStatus }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const m = status.model
  const date = (iso: string) =>
    new Intl.DateTimeFormat(intlLocale, {
      day: '2-digit',
      month: '2-digit',
      year: 'numeric',
    }).format(new Date(iso))
  const days = m ? (Date.parse(m.dataTo) - Date.parse(m.dataFrom)) / 86_400_000 : 0
  const number = (v: number) => new Intl.NumberFormat(intlLocale).format(v)

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('admin.ml.data')}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-4 text-sm">
        {m ? (
          <div>
            <p className="font-medium">
              {t('admin.ml.rows', { rows: number(m.rows), symbols: number(m.symbols) })}
            </p>
            <p className="text-muted-foreground">
              {t(m.dataDays > 0 ? 'admin.ml.rangeWithDays' : 'admin.ml.range', {
                from: date(m.dataFrom),
                to: date(m.dataTo),
                days: new Intl.NumberFormat(intlLocale, { maximumFractionDigits: 1 }).format(days),
                dataDays: number(m.dataDays),
              })}
            </p>
          </div>
        ) : (
          <p className="text-muted-foreground">{t('admin.ml.noModel')}</p>
        )}
        <div className="border-t pt-3">
          <p className="eyebrow">{t('admin.ml.activity')}</p>
          <p className="mt-1 font-medium">
            {t('admin.ml.lastHour', { count: status.activity.lastHour })}
          </p>
          <p className="text-muted-foreground">
            {t('admin.ml.lastPrediction', {
              time: status.activity.lastPredictionAt
                ? timeAgo(status.activity.lastPredictionAt, intlLocale)
                : t('admin.ml.never'),
            })}
          </p>
        </div>
      </CardContent>
    </Card>
  )
}

function FeaturesCard({ model }: { model: MLModel }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const tr = t as unknown as DynamicT
  const max = Math.max(...model.topFeatures.map((f) => f.importance), 0.0001)

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('admin.ml.features')}</CardTitle>
      </CardHeader>
      <CardContent>
        <ul className="space-y-2">
          {model.topFeatures.map((f) => {
            const calendar = CALENDAR_FEATURES.has(f.name)
            return (
              <li
                key={f.name}
                className="grid grid-cols-[10rem_1fr_3.5rem] items-center gap-3 text-sm"
              >
                <span className="truncate" title={f.name}>
                  {tr(`admin.ml.feature.${f.name}`, { defaultValue: f.name })}
                  {calendar && (
                    <span className="text-brand ml-1 text-[10px] font-semibold uppercase">
                      {t('admin.ml.calendar')}
                    </span>
                  )}
                </span>
                <span className="bg-muted h-2 overflow-hidden rounded-sm">
                  <span
                    className={cn('block h-full', calendar ? 'bg-orange' : 'bg-chart-4')}
                    style={{ width: `${(f.importance / max) * 100}%` }}
                  />
                </span>
                <span className="text-muted-foreground text-right tabular-nums">
                  {percent(f.importance, intlLocale)}
                </span>
              </li>
            )
          })}
        </ul>
      </CardContent>
    </Card>
  )
}

function FoldsCard({ model }: { model: MLModel }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const cell = (v: number | null) => (v != null ? percent(v, intlLocale) : '—')
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('admin.ml.folds')}</CardTitle>
      </CardHeader>
      <CardContent>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('admin.ml.fold')}</TableHead>
              <TableHead className="text-right">{t('admin.ml.metrics.dirAcc')}</TableHead>
              <TableHead className="text-right">{t('admin.ml.metrics.skill')}</TableHead>
              <TableHead className="text-right">{t('admin.ml.metrics.coverage')}</TableHead>
              <TableHead className="text-right">{t('admin.ml.samples')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {model.folds.map((f) => (
              <TableRow key={f.fold}>
                <TableCell>{f.fold}</TableCell>
                <TableCell className="text-right tabular-nums">{cell(f.dirAcc)}</TableCell>
                <TableCell className="text-right tabular-nums">
                  {f.skill != null ? f.skill.toFixed(4) : '—'}
                </TableCell>
                <TableCell className="text-right tabular-nums">{cell(f.coverage)}</TableCell>
                <TableCell className="text-right tabular-nums">
                  {new Intl.NumberFormat(intlLocale).format(f.samples)}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  )
}

function RunsCard({ runs }: { runs: MLRun[] }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const cell = (v: number | null) => (v != null ? percent(v, intlLocale) : '—')
  const dateTime = (iso: string) =>
    new Intl.DateTimeFormat(intlLocale, {
      day: '2-digit',
      month: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
    }).format(new Date(iso))

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('admin.ml.runs')}</CardTitle>
      </CardHeader>
      <CardContent>
        {runs.length === 0 ? (
          <p className="text-muted-foreground text-sm">{t('admin.ml.runsEmpty')}</p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('admin.ml.when')}</TableHead>
                <TableHead>{t('admin.ml.status')}</TableHead>
                <TableHead className="text-right">{t('admin.ml.metrics.dirAcc')}</TableHead>
                <TableHead className="text-right">{t('admin.ml.metrics.skill')}</TableHead>
                <TableHead className="text-right">{t('admin.ml.metrics.coverage')}</TableHead>
                <TableHead className="text-right">{t('admin.ml.samples')}</TableHead>
                <TableHead>{t('admin.ml.message')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {runs.map((r) => (
                <TableRow key={r.id}>
                  <TableCell className="whitespace-nowrap tabular-nums">
                    {dateTime(r.finishedAt)}
                  </TableCell>
                  <TableCell>
                    <span
                      className={cn(
                        'rounded-sm px-1.5 py-0.5 text-[11px] font-semibold whitespace-nowrap',
                        RUN_STYLE[r.status],
                      )}
                    >
                      {t(`admin.ml.runStatus.${r.status}`)}
                    </span>
                  </TableCell>
                  <TableCell className="text-right tabular-nums">{cell(r.dirAcc)}</TableCell>
                  <TableCell className="text-right tabular-nums">
                    {r.skill != null ? r.skill.toFixed(4) : '—'}
                  </TableCell>
                  <TableCell className="text-right tabular-nums">{cell(r.coverage)}</TableCell>
                  <TableCell className="text-right tabular-nums">
                    {r.rows != null ? new Intl.NumberFormat(intlLocale).format(r.rows) : '—'}
                  </TableCell>
                  <TableCell
                    className="text-muted-foreground max-w-[22rem] truncate"
                    title={r.message ?? ''}
                  >
                    {r.message ?? ''}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </CardContent>
    </Card>
  )
}

function percent(value: number, locale: string) {
  return new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 1 }).format(value)
}
