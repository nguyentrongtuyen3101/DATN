import type {
  ResetPasswordCodeRequiredState,
  ResetPasswordPasswordRequiredState,
} from '@azure/msal-browser/custom-auth'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'

import { msalInstance } from '@/lib/auth'

import {
  authErrorKey,
  finishSignIn,
  isStrongPassword,
  SIGN_IN_SCOPES,
  type AuthErrorKey,
} from '../native-auth'
import {
  AuthHeading,
  CodeField,
  FormError,
  PasswordField,
  SubmitButton,
  SwitchPrompt,
  TextField,
} from './auth-ui'

type Step =
  | { kind: 'email' }
  | { kind: 'code'; state: ResetPasswordCodeRequiredState }
  | { kind: 'password'; state: ResetPasswordPasswordRequiredState }

/** Quên mật khẩu: email -> mã xác minh gửi qua email -> mật khẩu mới -> đăng nhập luôn. */
export function ResetPasswordForm({ returnTo }: { returnTo: string | null }) {
  const { t } = useTranslation()
  const [step, setStep] = useState<Step>({ kind: 'email' })
  const [email, setEmail] = useState('')
  const [code, setCode] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState<AuthErrorKey | null>(null)
  const [pending, setPending] = useState(false)
  const query = returnTo ? `?returnTo=${encodeURIComponent(returnTo)}` : ''

  async function submit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    if (step.kind === 'password') {
      if (!isStrongPassword(password)) return setError('auth.errors.weakPassword')
      if (password !== confirm) return setError('auth.errors.passwordMismatch')
    }
    setPending(true)
    try {
      if (step.kind === 'email') {
        const result = await msalInstance.resetPassword({ username: email.trim() })
        if (result.error) setError(authErrorKey(result.error, 'reset'))
        else if (result.isCodeRequired()) setStep({ kind: 'code', state: result.state })
      } else if (step.kind === 'code') {
        const result = await step.state.submitCode(code)
        if (result.error) setError(authErrorKey(result.error, 'reset'))
        else if (result.isPasswordRequired()) setStep({ kind: 'password', state: result.state })
      } else {
        const result = await step.state.submitNewPassword(password)
        if (result.error) setError(authErrorKey(result.error, 'reset'))
        else if (result.isCompleted()) {
          // Đổi mật khẩu xong: đăng nhập luôn; không được thì về form đăng nhập với email điền sẵn
          const signIn = await result.state.signIn({ scopes: SIGN_IN_SCOPES })
          if (signIn.isCompleted() && signIn.data) finishSignIn(signIn.data.getAccount(), returnTo)
          else
            window.location.replace(
              `/login?${new URLSearchParams({ email: email.trim(), ...(returnTo && { returnTo }) })}`,
            )
          return
        }
      }
    } catch (e) {
      console.error('[auth]', e)
      setError('auth.errors.generic')
    }
    setPending(false)
  }

  return (
    <>
      <AuthHeading eyebrow={t('auth.reset.eyebrow')} title={t('auth.reset.title')}>
        {step.kind === 'email' && t('auth.reset.subtitle')}
        {step.kind === 'password' && t('auth.reset.newPasswordSubtitle')}
      </AuthHeading>

      <form onSubmit={submit} className="space-y-5" noValidate>
        {step.kind === 'email' && (
          <TextField
            label={t('auth.form.email')}
            type="email"
            autoComplete="username"
            autoFocus
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder={t('auth.form.emailPlaceholder')}
          />
        )}

        {step.kind === 'code' && (
          <CodeField
            email={email}
            codeLength={step.state.getCodeLength()}
            value={code}
            onChange={setCode}
            disabled={pending}
            onResend={async () => {
              const r = await step.state.resendCode()
              if (r.error) setError(authErrorKey(r.error, 'reset'))
              else if (r.isCodeRequired()) setStep({ kind: 'code', state: r.state })
              return !r.error
            }}
          />
        )}

        {step.kind === 'password' && (
          <>
            <PasswordField
              label={t('auth.form.newPassword')}
              autoComplete="new-password"
              autoFocus
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              hint={t('auth.form.passwordRule')}
            />
            <PasswordField
              label={t('auth.form.confirmPassword')}
              autoComplete="new-password"
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
            />
          </>
        )}

        <FormError>{error && t(error)}</FormError>
        <SubmitButton
          pending={pending}
          disabled={
            step.kind === 'email'
              ? !email.trim()
              : step.kind === 'code'
                ? code.length === 0
                : !password || !confirm
          }
        >
          {step.kind === 'email'
            ? t('auth.reset.sendCode')
            : step.kind === 'code'
              ? t('auth.code.verify')
              : t('auth.reset.submit')}
        </SubmitButton>
      </form>

      <SwitchPrompt
        question={t('auth.reset.remembered')}
        action={t('auth.signUp.signIn')}
        to={`/login${query}`}
      />
    </>
  )
}
