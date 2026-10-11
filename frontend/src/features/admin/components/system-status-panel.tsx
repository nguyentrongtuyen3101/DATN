import { AlertTriangle, CheckCircle2, CircleDashed, XCircle } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState, LoadingState } from '@/components/page-state'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { useLanguage } from '@/lib/i18n'

import { useSystemStatus } from '../hooks'
import type { QueueStatus, ServiceStatus } from '../types'

// Queue chính tồn quá chừng này message = consumer xử lý không kịp
const BACKLOG_WARNING = 1000

const compact = (value: number, locale: string) =>
  new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 }).format(value)

function formatBytes(bytes: number, locale: string) {
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let value = bytes
  let unit = 0
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024
    unit++
  }
  return `${new Intl.NumberFormat(locale, { maximumFractionDigits: 1 }).format(value)} ${units[unit]}`
}

/** "3 phút trước" / "2 giờ trước" theo ngôn ngữ đang chọn. */
function timeAgo(iso: string, locale: string) {
  const seconds = Math.round((Date.parse(iso) - Date.now()) / 1000)
  const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
  const abs = Math.abs(seconds)
  if (abs < 60) return rtf.format(seconds, 'second')
  if (abs < 3600) return rtf.format(Math.round(seconds / 60), 'minute')
  if (abs < 86400) return rtf.format(Math.round(seconds / 3600), 'hour')
  return rtf.format(Math.round(seconds / 86400), 'day')
}

/** Đọc trường lồng trong JSON /health của service khác, vd get(detail, 'ssiStream', 'connected'). */
function get(obj: unknown, ...path: string[]): unknown {
  return path.reduce<unknown>(
    (cur, key) =>
      cur && typeof cur === 'object' ? (cur as Record<string, unknown>)[key] : undefined,
    obj,
  )
}

export function SystemStatusPanel() {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const status = useSystemStatus()

  if (status.isPending) return <LoadingState />
  if (status.error) return <ErrorState error={status.error} />
  const s = status.data
  const data = s.data

  return (
    <div className="space-y-6">
      <p className="text-muted-foreground text-xs">
        {t('admin.system.checkedAt', { time: timeAgo(s.checkedAt, intlLocale) })}
      </p>

      <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-6">
        <StatTile
          label={t('admin.system.ticksPerMinute')}
          value={data ? compact(data.ticksLastMinute, intlLocale) : '—'}
        />
        <StatTile
          label={t('admin.system.latestTick')}
          value={data?.latestTickAt ? timeAgo(data.latestTickAt, intlLocale) : '—'}
        />
        <StatTile
          label={t('admin.system.liveClients')}
          value={compact(s.liveClients, intlLocale)}
          hint={t('admin.system.liveTickers', { count: s.liveTickers })}
        />
        <StatTile
          label={t('admin.system.predictions')}
          value={data ? compact(data.predictionsLastHour, intlLocale) : '—'}
        />
        <StatTile
          label={t('admin.system.databaseSize')}
          value={data ? formatBytes(data.databaseBytes, intlLocale) : '—'}
        />
        <StatTile
          label={t('admin.system.backendStarted')}
          value={timeAgo(s.startedAt, intlLocale)}
        />
      </div>
      {s.dataError && <p className="text-destructive text-sm">{s.dataError}</p>}

      <div className="grid gap-4 md:grid-cols-2">
        {s.services.map((svc) => (
          <ServiceCard key={svc.name} service={svc} />
        ))}
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t('admin.system.queues')}</CardTitle>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('admin.system.queue')}</TableHead>
                  <TableHead className="text-right">{t('admin.system.messages')}</TableHead>
                  <TableHead className="text-right">{t('admin.system.consumers')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {s.queues.map((q) => (
                  <QueueRow key={q.name} queue={q} />
                ))}
              </TableBody>
            </Table>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>{t('admin.system.symbols')}</CardTitle>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('admin.system.assetType')}</TableHead>
                  <TableHead className="text-right">{t('admin.system.active')}</TableHead>
                  <TableHead className="text-right">{t('admin.system.tracked')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {(data?.symbols ?? []).map((c) => (
                  <TableRow key={c.assetType}>
                    <TableCell>{t(`symbols.assetType.${c.assetType}`)}</TableCell>
                    <TableCell className="text-right tabular-nums">
                      {c.active.toLocaleString(intlLocale)}
                    </TableCell>
                    <TableCell className="text-right tabular-nums">
                      {c.tracked.toLocaleString(intlLocale)}
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>
    </div>
  )
}

function StatTile({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <Card size="sm">
      <CardContent className="space-y-1">
        <p className="text-muted-foreground text-xs">{label}</p>
        <p className="text-xl font-semibold tracking-tight">{value}</p>
        {hint && <p className="text-muted-foreground text-xs">{hint}</p>}
      </CardContent>
    </Card>
  )
}

/** Trạng thái luôn đi kèm icon + chữ, không chỉ dựa vào màu. */
function StateBadge({ ok, label }: { ok: boolean | undefined; label: string }) {
  if (ok === undefined) {
    return (
      <Badge variant="secondary">
        <CircleDashed />
        {label}
      </Badge>
    )
  }
  return (
    <Badge variant={ok ? 'success' : 'destructive'}>
      {ok ? <CheckCircle2 /> : <XCircle />}
      {label}
    </Badge>
  )
}

function ServiceCard({ service }: { service: ServiceStatus }) {
  const { t } = useTranslation()
  const rows: { label: string; value: ReactNode }[] = []
  const yesNo = (v: unknown) =>
    typeof v === 'boolean' ? (
      <StateBadge ok={v} label={t(v ? 'admin.system.yes' : 'admin.system.no')} />
    ) : (
      '—'
    )

  if (service.detail && get(service.detail, 'rabbitmq') !== undefined) {
    // Data_Collector /health
    rows.push(
      { label: 'RabbitMQ', value: yesNo(get(service.detail, 'rabbitmq', 'connected')) },
      {
        label: t('admin.system.ssiStream'),
        value:
          get(service.detail, 'ssiStream', 'enabled') === false
            ? t('admin.system.disabled')
            : yesNo(get(service.detail, 'ssiStream', 'connected')),
      },
      {
        label: t('admin.system.tradingTime'),
        value: yesNo(get(service.detail, 'market', 'isTradingTime')),
      },
    )
  }
  const models = get(service.detail, 'models')
  if (models && typeof models === 'object') {
    // ML service /health: mô hình đang dùng của từng loại tài sản
    for (const [asset, name] of Object.entries(models as Record<string, unknown>)) {
      rows.push({
        label: t(`symbols.assetType.${asset}`, { defaultValue: asset }),
        value: name ? <code className="text-xs">{String(name)}</code> : t('admin.system.noModel'),
      })
    }
  }

  return (
    <Card>
      <CardHeader className="flex flex-row items-center justify-between gap-3">
        <CardTitle>{service.name}</CardTitle>
        <StateBadge
          ok={service.up}
          label={t(service.up ? 'admin.system.up' : 'admin.system.down')}
        />
      </CardHeader>
      <CardContent className="space-y-3 text-sm">
        <p className="text-muted-foreground text-xs">
          {service.url} · {service.latencyMs} ms
        </p>
        {service.error && <p className="text-destructive text-xs">{service.error}</p>}
        {rows.length > 0 && (
          <dl className="grid grid-cols-[minmax(0,10rem)_1fr] items-center gap-x-4 gap-y-2">
            {rows.map((r) => (
              <div key={r.label} className="contents">
                <dt className="text-muted-foreground">{r.label}</dt>
                <dd>{r.value}</dd>
              </div>
            ))}
          </dl>
        )}
      </CardContent>
    </Card>
  )
}

function QueueRow({ queue }: { queue: QueueStatus }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const isDlq = queue.name.endsWith('.dlq')
  // DLQ có message = có tick / danh mục lỗi cần xem; queue chính tồn nhiều = xử lý không kịp
  const warn = !queue.error && (isDlq ? queue.messages > 0 : queue.messages > BACKLOG_WARNING)

  return (
    <TableRow>
      <TableCell>
        <code className="text-xs">{queue.name}</code>
        {queue.error && (
          <p className="text-destructive text-xs">{t('admin.system.queueMissing')}</p>
        )}
      </TableCell>
      <TableCell className="text-right tabular-nums">
        <span className="inline-flex items-center gap-1">
          {warn && (
            <AlertTriangle
              className="text-destructive size-3.5"
              aria-label={t(isDlq ? 'admin.system.dlqWarning' : 'admin.system.backlogWarning')}
            />
          )}
          {queue.error ? '—' : queue.messages.toLocaleString(intlLocale)}
        </span>
      </TableCell>
      <TableCell className="text-right tabular-nums">
        {queue.error ? '—' : queue.consumers}
      </TableCell>
    </TableRow>
  )
}
