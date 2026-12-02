import { useTranslation } from 'react-i18next'
import { useSearchParams } from 'react-router'

import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { MLMonitorPanel, SystemStatusPanel, UserStatsPanel, UsersTable } from '@/features/admin'

const TABS = ['system', 'ml', 'users', 'stats'] as const
type Tab = (typeof TABS)[number]

export function AdminPage() {
  const { t } = useTranslation()
  const [searchParams, setSearchParams] = useSearchParams()
  const tab: Tab = TABS.find((x) => x === searchParams.get('tab')) ?? 'system'

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div>
          <h1 className="display text-4xl sm:text-5xl">{t('admin.title')}</h1>
          <p className="text-muted-foreground mt-1">{t('admin.subtitle')}</p>
        </div>
        <Tabs
          value={tab}
          onValueChange={(v) =>
            setSearchParams(v === 'system' ? {} : { tab: v }, { replace: true })
          }
        >
          <TabsList>
            {TABS.map((x) => (
              <TabsTrigger key={x} value={x}>
                {t(`admin.tabs.${x}`)}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
      </div>
      {tab === 'system' && <SystemStatusPanel />}
      {tab === 'ml' && <MLMonitorPanel />}
      {tab === 'users' && <UsersTable />}
      {tab === 'stats' && <UserStatsPanel />}
    </div>
  )
}
