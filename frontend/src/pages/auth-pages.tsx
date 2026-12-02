import type { ReactNode } from 'react'
import { Navigate, useSearchParams } from 'react-router'

import { ResetPasswordForm, SignInForm, SignUpForm, useCurrentUser } from '@/features/auth'
import { safeReturnTo } from '@/lib/auth'

/** Đã đăng nhập thì không ở lại trang đăng nhập / đăng ký (trừ khi bị đưa về vì phiên hết hạn). */
function GuestOnly({ children }: { children: ReactNode }) {
  const [params] = useSearchParams()
  const { isAuthenticated } = useCurrentUser()
  if (isAuthenticated && params.get('reason') !== 'expired') {
    return <Navigate to={safeReturnTo(params.get('returnTo'))} replace />
  }
  return children
}

export function LoginPage() {
  const [params] = useSearchParams()
  return (
    <GuestOnly>
      <SignInForm
        returnTo={params.get('returnTo')}
        expired={params.get('reason') === 'expired'}
        defaultEmail={params.get('email') ?? ''}
      />
    </GuestOnly>
  )
}

export function RegisterPage() {
  const [params] = useSearchParams()
  return (
    <GuestOnly>
      <SignUpForm returnTo={params.get('returnTo')} />
    </GuestOnly>
  )
}

export function ForgotPasswordPage() {
  const [params] = useSearchParams()
  return (
    <GuestOnly>
      <ResetPasswordForm returnTo={params.get('returnTo')} />
    </GuestOnly>
  )
}
