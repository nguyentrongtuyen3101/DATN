import type { SignInCodeRequiredState } from '@azure/msal-browser/custom-auth'
import { ArrowRight } from 'lucide-react'
import { useState, type FormEvent } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { msalInstance } from '@/lib/auth'

import {
  authErrorKey,
  finishSignIn,
  SIGN_IN_SCOPES,
  signInOnEntraPage,
  type AuthErrorKey,
} from '../native-auth'
import {
  AuthHeading,
  CodeField,
  FormError,
  FormNotice,
  GoogleButton,
  OrDivider,
  PasswordField,
  SubmitButton,
  SwitchPrompt,
  TextField,
} from './auth-ui'

type Props = {
  returnTo: string | null
  /** Bị đưa về đây vì phiên đăng nhập hết hạn -> hiện lời nhắc */
  expired?: boolean
  /** Email điền sẵn (vd. vừa đặt lại mật khẩu) */
  defaultEmail?: string
}

/**
 * Đăng nhập bằng email + mật khẩu (API native của Entra, không rời trang) hoặc Google (chuyển qua Entra -> Google).
 * Tài khoản dùng mã email thay mật khẩu (nếu user flow bật) -> thêm bước nhập mã.
 */
export function SignInForm({ returnTo, expired, defaultEmail = '' }: Props) {
  const { t } = useTranslation()
  const [email, setEmail] = useState(defaultEmail)
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [codeState, setCodeState] = useState<SignInCodeRequiredState | null>(null)
  const [error, setError] = useState<AuthErrorKey | null>(null)
  const [pending, setPending] = useState(false)
  const query = returnTo ? `?returnTo=${encodeURIComponent(returnTo)}` : ''

  async function submit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    setPending(true)
    try {
      const result = codeState
        ? await codeState.submitCode(code)
        : await msalInstance.signIn({ username: email.trim(), password, scopes: SIGN_IN_SCOPES })

      if (result.isCompleted() && result.data) {
        finishSignIn(result.data.getAccount(), returnTo)
        return // giữ trạng thái đang tải tới khi trang chuyển
      }
      if ('isCodeRequired' in result && result.isCodeRequired()) {
        setCodeState(result.state)
      } else if (result.isFailed()) {
        if (result.error?.isRedirectRequired()) {
          await signInOnEntraPage(email.trim(), returnTo)
          return
        }
        setError(authErrorKey(result.error, 'signIn'))
      } else {
        // Bước Entra yêu cầu mà form chưa hỗ trợ (MFA, đăng ký phương thức xác thực) -> trang của Entra
        await signInOnEntraPage(email.trim(), returnTo)
        return
      }
    } catch (e) {
      console.error('[auth]', e)
      setError('auth.errors.generic')
    }
    setPending(false)
  }

  return (
    <>
      <AuthHeading eyebrow={t('auth.signIn.eyebrow')} title={t('auth.signIn.title')} />
      {expired && !codeState && (
        <div className="mb-6">
          <FormNotice>{t('auth.signIn.expired')}</FormNotice>
        </div>
      )}

      {!codeState && (
        <>
          <GoogleButton returnTo={returnTo ?? '/'} label={t('auth.google')} />
          <OrDivider />
        </>
      )}

      <form onSubmit={submit} className="space-y-5" noValidate>
        {codeState ? (
          <CodeField
            email={email}
            codeLength={codeState.getCodeLength()}
            value={code}
            onChange={setCode}
            disabled={pending}
            onResend={async () => {
              const r = await codeState.resendCode()
              if (r.error) setError(authErrorKey(r.error, 'signIn'))
              else if (r.isCodeRequired()) setCodeState(r.state)
              return !r.error
            }}
          />
        ) : (
          <>
            <TextField
              label={t('auth.form.email')}
              type="email"
              autoComplete="username"
              autoFocus={!defaultEmail}
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder={t('auth.form.emailPlaceholder')}
            />
            <PasswordField
              label={t('auth.form.password')}
              autoComplete="current-password"
              autoFocus={!!defaultEmail}
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              aside={
                <Link
                  to={`/forgot-password${query}`}
                  className="text-brand inline-flex items-center gap-1 text-xs font-semibold hover:underline"
                >
                  {t('auth.signIn.forgot')}
                  <ArrowRight className="size-3" />
                </Link>
              }
            />
          </>
        )}

        <FormError>{error && t(error)}</FormError>
        <SubmitButton
          pending={pending}
          disabled={codeState ? code.length === 0 : !email.trim() || !password}
        >
          {codeState ? t('auth.code.verify') : t('auth.signIn.submit')}
        </SubmitButton>
      </form>

      <SwitchPrompt
        question={t('auth.signIn.noAccount')}
        action={t('auth.signIn.register')}
        to={`/register${query}`}
      />
    </>
  )
}
