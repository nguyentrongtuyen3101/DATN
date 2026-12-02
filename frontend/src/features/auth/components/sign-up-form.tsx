import type {
  SignUpAttributesRequiredState,
  SignUpCodeRequiredState,
  SignUpCompletedState,
  SignUpPasswordRequiredState,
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
  GoogleButton,
  OrDivider,
  PasswordField,
  SubmitButton,
  SwitchPrompt,
  TextField,
} from './auth-ui'

// Các bước Entra có thể đòi sau khi gửi email: mã xác minh -> (mật khẩu) -> (thuộc tính user flow yêu cầu)
type Step =
  | { kind: 'start' }
  | { kind: 'code'; state: SignUpCodeRequiredState }
  | { kind: 'password'; state: SignUpPasswordRequiredState }
  | { kind: 'attributes'; state: SignUpAttributesRequiredState }

type NextResult = {
  isFailed(): boolean
  isCompleted?(): boolean
  isCodeRequired?(): boolean
  isPasswordRequired?(): boolean
  isAttributesRequired?(): boolean
  state: unknown
  error?: Parameters<typeof authErrorKey>[0]
}

// Thuộc tính có sẵn của Entra -> nhãn tiếng Việt / Anh / Trung; thuộc tính khác hiện đúng tên
const KNOWN_ATTRIBUTES = ['displayName', 'givenName', 'surname', 'city', 'country'] as const
type KnownAttribute = (typeof KNOWN_ATTRIBUTES)[number]
const isKnownAttribute = (name: string): name is KnownAttribute =>
  (KNOWN_ATTRIBUTES as readonly string[]).includes(name)

/**
 * Đăng ký bằng email + mật khẩu: nhập email, tên, mật khẩu -> Entra gửi mã xác minh tới email -> nhập mã
 * -> tạo tài khoản và đăng nhập luôn (không cần nhập lại mật khẩu).
 */
export function SignUpForm({ returnTo }: { returnTo: string | null }) {
  const { t } = useTranslation()
  const [step, setStep] = useState<Step>({ kind: 'start' })
  const [email, setEmail] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')
  const [code, setCode] = useState('')
  const [attributes, setAttributes] = useState<Record<string, string>>({})
  const [error, setError] = useState<AuthErrorKey | null>(null)
  const [pending, setPending] = useState(false)
  const query = returnTo ? `?returnTo=${encodeURIComponent(returnTo)}` : ''

  /** Tài khoản đã tạo xong: đăng nhập luôn bằng continuation token của Entra. */
  async function signInAfterSignUp(state: SignUpCompletedState) {
    const result = await state.signIn({ scopes: SIGN_IN_SCOPES })
    if (result.isCompleted() && result.data) {
      finishSignIn(result.data.getAccount(), returnTo)
      return true
    }
    // Tài khoản đã tạo nhưng không tự đăng nhập được -> về trang đăng nhập
    window.location.replace(`/login${query}`)
    return true
  }

  /** Chuyển bước theo kết quả Entra trả về; true = đang rời trang (giữ trạng thái tải). */
  async function advance(result: NextResult): Promise<boolean> {
    if (result.isFailed()) {
      setError(authErrorKey(result.error, 'signUp'))
      return false
    }
    if (result.isCompleted?.()) return signInAfterSignUp(result.state as SignUpCompletedState)
    if (result.isCodeRequired?.()) {
      setCode('')
      setStep({ kind: 'code', state: result.state as SignUpCodeRequiredState })
    } else if (result.isPasswordRequired?.()) {
      setStep({ kind: 'password', state: result.state as SignUpPasswordRequiredState })
    } else if (result.isAttributesRequired?.()) {
      setStep({ kind: 'attributes', state: result.state as SignUpAttributesRequiredState })
    }
    return false
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    setError(null)
    if ((step.kind === 'start' || step.kind === 'password') && !isStrongPassword(password)) {
      setError('auth.errors.weakPassword')
      return
    }
    setPending(true)
    let leaving = false
    try {
      switch (step.kind) {
        case 'start': {
          const name = displayName.trim()
          const input = { username: email.trim(), password }
          let result = await msalInstance.signUp(
            name ? { ...input, attributes: { displayName: name } } : input,
          )
          // User flow không thu thập "Tên hiển thị" -> Entra từ chối thuộc tính lạ: đăng ký lại không kèm tên
          if (name && result.isFailed() && result.error?.isAttributesValidationFailed()) {
            result = await msalInstance.signUp(input)
          }
          leaving = await advance(result)
          break
        }
        case 'code':
          leaving = await advance(await step.state.submitCode(code))
          break
        case 'password':
          leaving = await advance(await step.state.submitPassword(password))
          break
        case 'attributes':
          leaving = await advance(await step.state.submitAttributes(attributes))
          break
      }
    } catch (e) {
      console.error('[auth]', e)
      setError('auth.errors.generic')
    }
    if (!leaving) setPending(false)
  }

  const requiredAttributes = step.kind === 'attributes' ? step.state.getRequiredAttributes() : []

  return (
    <>
      <AuthHeading eyebrow={t('auth.signUp.eyebrow')} title={t('auth.signUp.title')}>
        {step.kind === 'start' && t('auth.signUp.subtitle')}
      </AuthHeading>

      {step.kind === 'start' && (
        <>
          <GoogleButton returnTo={returnTo ?? '/'} label={t('auth.googleSignUp')} />
          <OrDivider />
        </>
      )}

      <form onSubmit={submit} className="space-y-5" noValidate>
        {step.kind === 'start' && (
          <>
            <TextField
              label={t('auth.form.displayName')}
              autoComplete="name"
              autoFocus
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              placeholder={t('auth.form.displayNamePlaceholder')}
            />
            <TextField
              label={t('auth.form.email')}
              type="email"
              autoComplete="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder={t('auth.form.emailPlaceholder')}
            />
          </>
        )}

        {(step.kind === 'start' || step.kind === 'password') && (
          <PasswordField
            label={t('auth.form.password')}
            autoComplete="new-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            hint={t('auth.form.passwordRule')}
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
              if (r.error) setError(authErrorKey(r.error, 'signUp'))
              else if (r.isCodeRequired()) setStep({ kind: 'code', state: r.state })
              return !r.error
            }}
          />
        )}

        {requiredAttributes.map((attr) => (
          <TextField
            key={attr.name}
            label={isKnownAttribute(attr.name) ? t(`auth.attributes.${attr.name}`) : attr.name}
            required={attr.required}
            value={attributes[attr.name] ?? ''}
            onChange={(e) => setAttributes((prev) => ({ ...prev, [attr.name]: e.target.value }))}
          />
        ))}

        <FormError>{error && t(error)}</FormError>
        <SubmitButton
          pending={pending}
          disabled={
            step.kind === 'start'
              ? !email.trim() || !password
              : step.kind === 'code'
                ? code.length === 0
                : step.kind === 'password' && !password
          }
        >
          {step.kind === 'code' ? t('auth.code.verify') : t('auth.signUp.submit')}
        </SubmitButton>
      </form>

      <SwitchPrompt
        question={t('auth.signUp.hasAccount')}
        action={t('auth.signUp.signIn')}
        to={`/login${query}`}
      />
    </>
  )
}
