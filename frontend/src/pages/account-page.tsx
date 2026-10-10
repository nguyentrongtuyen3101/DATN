import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { useCurrentUser } from '@/features/auth'

export function AccountPage() {
  const { t } = useTranslation()
  const { displayName, email, user, roles } = useCurrentUser()

  return (
    <Card className="mx-auto max-w-2xl">
      <CardHeader>
        <CardTitle>{t('account.title')}</CardTitle>
        <CardDescription>{t('account.description')}</CardDescription>
      </CardHeader>
      <CardContent>
        <dl className="grid grid-cols-[10rem_1fr] gap-x-4 gap-y-3 text-sm">
          <Row label={t('account.displayName')}>{displayName}</Row>
          <Row label={t('account.email')}>{email}</Row>
          <Row label={t('account.roles')}>
            <div className="flex gap-2">
              {roles.map((r) => (
                <Badge key={r} variant={r === 'admin' ? 'default' : 'secondary'}>
                  {t(`account.role.${r}`)}
                </Badge>
              ))}
            </div>
          </Row>
          <Row label={t('account.systemId')}>
            <code className="text-xs">{user?.id}</code>
          </Row>
          <Row label={t('account.entraOid')}>
            <code className="text-xs">{user?.entraOid}</code>
          </Row>
        </dl>
      </CardContent>
    </Card>
  )
}

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <>
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="min-w-0 break-all">{children}</dd>
    </>
  )
}
