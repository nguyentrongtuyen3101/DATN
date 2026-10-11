import { useTranslation } from 'react-i18next'

import { ErrorState, LoadingState } from '@/components/page-state'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

import { useUserStats } from '../hooks'
import type { StatBucket } from '../types'

const UNKNOWN = 'unknown'
// Tỉnh / thành: hiện chừng này nhóm nhiều nhất, phần còn lại gộp vào "Khác"
const TOP_CITIES = 10

/** Biểu đồ phân bố người dùng theo hồ sơ (tuổi, giới tính, tỉnh / thành, hồ sơ đầu tư). */
export function UserStatsPanel() {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const stats = useUserStats()

  if (stats.isPending) return <LoadingState />
  if (stats.error) return <ErrorState error={stats.error} />
  const s = stats.data
  const pct = (n: number) =>
    new Intl.NumberFormat(intlLocale, { style: 'percent', maximumFractionDigits: 0 }).format(
      s.totalUsers ? n / s.totalUsers : 0,
    )
  // Khoá dịch ghép từ dữ liệu API (vd account.genderOption.female) nên không kiểm tra kiểu được lúc biên dịch;
  // khoá lạ thì hiện nguyên giá trị
  const tDynamic = t as unknown as (key: string, options: { defaultValue: string }) => string
  const label = (prefix: string) => (key: string) =>
    key === UNKNOWN ? t('admin.stats.unknown') : tDynamic(`${prefix}.${key}`, { defaultValue: key })

  const cities = s.cities.filter((b) => b.key !== UNKNOWN)
  const others = cities.slice(TOP_CITIES).reduce((sum, b) => sum + b.count, 0)
  const cityBuckets = [
    ...cities.slice(0, TOP_CITIES),
    ...(others > 0 ? [{ key: 'other', count: others }] : []),
    ...s.cities.filter((b) => b.key === UNKNOWN),
  ]

  return (
    <div className="space-y-6">
      {!s.directoryConfigured && (
        <Alert>
          <AlertDescription>{t('admin.users.directoryOff')}</AlertDescription>
        </Alert>
      )}
      {s.directoryError && (
        <Alert variant="destructive">
          <AlertDescription>
            {t('admin.users.directoryError', { error: s.directoryError })}
          </AlertDescription>
        </Alert>
      )}

      <div className="grid grid-cols-2 gap-3 md:grid-cols-3">
        <Tile label={t('admin.stats.totalUsers')} value={s.totalUsers.toLocaleString(intlLocale)} />
        <Tile
          label={t('admin.stats.profilesFound')}
          value={s.profilesFound.toLocaleString(intlLocale)}
          hint={pct(s.profilesFound)}
        />
        <Tile
          label={t('admin.stats.emailOptIn')}
          value={s.emailOptIn.toLocaleString(intlLocale)}
          hint={pct(s.emailOptIn)}
        />
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <BarCard
          title={t('admin.stats.age')}
          buckets={s.ageGroups}
          labelOf={label('admin.stats.ageGroup')}
          total={s.totalUsers}
        />
        <BarCard
          title={t('admin.stats.gender')}
          buckets={s.gender}
          labelOf={label('account.genderOption')}
          total={s.totalUsers}
        />
        <BarCard
          title={t('admin.stats.market')}
          buckets={s.markets}
          labelOf={label('account.marketOption')}
          total={s.totalUsers}
        />
        <BarCard
          title={t('admin.stats.experience')}
          buckets={s.experiences}
          labelOf={label('account.experienceOption')}
          total={s.totalUsers}
        />
        <BarCard
          title={t('admin.stats.risk')}
          buckets={s.risks}
          labelOf={label('account.riskOption')}
          total={s.totalUsers}
        />
        <BarCard
          title={t('admin.stats.city')}
          buckets={cityBuckets}
          labelOf={(key) =>
            key === UNKNOWN
              ? t('admin.stats.unknown')
              : key === 'other'
                ? t('admin.stats.otherCities')
                : key
          }
          total={s.totalUsers}
        />
      </div>
    </div>
  )
}

function Tile({ label, value, hint }: { label: string; value: string; hint?: string }) {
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

/**
 * Cột ngang 1 màu (1 chuỗi dữ liệu nên không cần chú thích): độ dài theo số người, số + tỉ lệ ghi ngay cạnh,
 * nhóm "chưa điền" màu xám để lùi xuống. Rê chuột vào hàng hiện đầy đủ số liệu.
 */
function BarCard({
  title,
  buckets,
  labelOf,
  total,
}: {
  title: string
  buckets: StatBucket[]
  labelOf: (key: string) => string
  total: number
}) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const max = Math.max(1, ...buckets.map((b) => b.count))
  const percent = (n: number) =>
    new Intl.NumberFormat(intlLocale, { style: 'percent', maximumFractionDigits: 0 }).format(
      total ? n / total : 0,
    )

  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
      </CardHeader>
      <CardContent>
        <ul className="space-y-2.5" aria-label={title}>
          {buckets.map((b) => {
            const name = labelOf(b.key)
            const muted = b.key === UNKNOWN
            return (
              <li
                key={b.key}
                className="group grid grid-cols-[7.5rem_1fr_auto] items-center gap-3 text-sm"
                title={t('admin.stats.tooltip', {
                  name,
                  count: b.count,
                  percent: percent(b.count),
                })}
              >
                <span className={cn('truncate', muted && 'text-muted-foreground')}>{name}</span>
                <span className="bg-muted h-2.5 overflow-hidden rounded-full">
                  <span
                    className={cn(
                      'block h-full rounded-full transition-[width,opacity] group-hover:opacity-80',
                      muted ? 'bg-muted-foreground/40' : 'bg-brand',
                    )}
                    style={{ width: `${(b.count / max) * 100}%` }}
                  />
                </span>
                <span className="text-muted-foreground text-right text-xs tabular-nums">
                  <span className="text-foreground font-medium">{b.count}</span> ·{' '}
                  {percent(b.count)}
                </span>
              </li>
            )
          })}
        </ul>
      </CardContent>
    </Card>
  )
}
