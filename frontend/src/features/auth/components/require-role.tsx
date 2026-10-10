import { InteractionStatus } from '@azure/msal-browser'
import { useMsal } from '@azure/msal-react'
import { LogIn, ShieldX } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { ErrorState, LoadingState } from '@/components/page-state'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { login } from '@/lib/auth'

import { useCurrentUser } from '../hooks'
import type { Role } from '../types'

/** Chỉ render children khi đã đăng nhập và có role yêu cầu; ngược lại hiện màn hình tương ứng. */
export function RequireRole({ role, children }: { role: Role; children: ReactNode }) {
  const { t } = useTranslation()
  const { inProgress } = useMsal()
  const { isAuthenticated, isLoading, error, hasRole } = useCurrentUser()

  // Đang xử lý redirect từ Entra về -> chưa biết đăng nhập hay chưa
  if (inProgress !== InteractionStatus.None || isLoading) return <LoadingState />

  if (!isAuthenticated) {
    return (
      <StatusCard
        icon={<LogIn />}
        title={t('auth.loginRequired.title')}
        description={t('auth.loginRequired.description')}
        action={<Button onClick={() => void login()}>{t('auth.login')}</Button>}
      />
    )
  }

  if (error) return <ErrorState error={error} title={t('auth.checkFailed')} />

  if (!hasRole(role)) {
    return (
      <StatusCard
        icon={<ShieldX />}
        title={t('auth.forbidden.title')}
        description={t('auth.forbidden.description')}
      />
    )
  }

  return children
}

function StatusCard(props: {
  icon: ReactNode
  title: string
  description: string
  action?: ReactNode
}) {
  return (
    <Card className="mx-auto max-w-md text-center">
      <CardHeader>
        <div className="text-muted-foreground mx-auto [&_svg]:size-8">{props.icon}</div>
        <CardTitle>{props.title}</CardTitle>
        <CardDescription>{props.description}</CardDescription>
      </CardHeader>
      {props.action && <CardContent>{props.action}</CardContent>}
    </Card>
  )
}
