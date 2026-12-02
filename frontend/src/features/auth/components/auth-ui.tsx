import { ArrowRight, Eye, EyeOff, LoaderCircle } from 'lucide-react'
import { useEffect, useId, useState, type ComponentProps, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { Button } from '@/components/ui/button'
import { loginWithGoogle } from '@/lib/auth'
import { cn } from '@/lib/utils'

/*
 * Các mảnh giao diện dùng chung của trang đăng nhập / đăng ký / quên mật khẩu (cột phải của AuthLayout):
 * nhãn in hoa nhỏ, ô nhập cao, nút cam full chiều ngang, vạch "hoặc", dòng chuyển trang có ô mũi tên.
 */

export function AuthHeading({
  eyebrow,
  title,
  children,
}: {
  eyebrow: string
  title: string
  children?: ReactNode
}) {
  return (
    <div className="mb-8">
      <p className="eyebrow text-brand">{eyebrow}</p>
      <h1 className="display mt-3 text-[2.75rem] leading-[1.12] uppercase">{title}</h1>
      {children && (
        <div className="text-muted-foreground mt-3 text-sm leading-relaxed">{children}</div>
      )}
    </div>
  )
}

const INPUT =
  'bg-card border-input placeholder:text-muted-foreground/70 focus-visible:border-orange focus-visible:ring-orange/20 aria-invalid:border-destructive h-11 w-full rounded-sm border px-3.5 text-sm outline-none transition-[border-color,box-shadow] focus-visible:ring-3 disabled:opacity-60'

type FieldProps = ComponentProps<'input'> & { label: string; hint?: ReactNode; aside?: ReactNode }

export function TextField({ label, hint, aside, className, ...props }: FieldProps) {
  const id = useId()
  return (
    <div className="space-y-2">
      <div className="flex items-baseline justify-between gap-3">
        <label htmlFor={id} className="text-[11px] font-bold tracking-[0.12em] uppercase">
          {label}
        </label>
        {aside}
      </div>
      <input id={id} className={cn(INPUT, className)} {...props} />
      {hint && <p className="text-muted-foreground text-xs">{hint}</p>}
    </div>
  )
}

export function PasswordField({ label, hint, aside, className, ...props }: FieldProps) {
  const { t } = useTranslation()
  const id = useId()
  const [visible, setVisible] = useState(false)
  return (
    <div className="space-y-2">
      <div className="flex items-baseline justify-between gap-3">
        <label htmlFor={id} className="text-[11px] font-bold tracking-[0.12em] uppercase">
          {label}
        </label>
        {aside}
      </div>
      <div className="relative">
        <input
          id={id}
          type={visible ? 'text' : 'password'}
          className={cn(INPUT, 'pr-11', className)}
          {...props}
        />
        <button
          type="button"
          onClick={() => setVisible((v) => !v)}
          aria-label={visible ? t('auth.form.hidePassword') : t('auth.form.showPassword')}
          className="text-muted-foreground hover:text-foreground absolute inset-y-0 right-0 flex w-11 items-center justify-center"
        >
          {visible ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
        </button>
      </div>
      {hint && <p className="text-muted-foreground text-xs">{hint}</p>}
    </div>
  )
}

export function SubmitButton({
  pending,
  children,
  ...props
}: ComponentProps<'button'> & { pending?: boolean }) {
  return (
    <Button
      type="submit"
      className="h-11 w-full text-[13px]"
      disabled={pending || props.disabled}
      {...props}
    >
      {pending && <LoaderCircle className="animate-spin" />}
      {children}
    </Button>
  )
}

export function FormError({ children }: { children?: ReactNode }) {
  if (!children) return null
  return (
    <div
      role="alert"
      className="border-down/40 bg-down/10 text-down rounded-sm border px-3.5 py-2.5 text-sm"
    >
      {children}
    </div>
  )
}

export function FormNotice({ children }: { children?: ReactNode }) {
  if (!children) return null
  return (
    <div className="border-orange/50 bg-orange/10 rounded-sm border px-3.5 py-2.5 text-sm">
      {children}
    </div>
  )
}

export function OrDivider() {
  const { t } = useTranslation()
  return (
    <div className="text-muted-foreground my-6 flex items-center gap-4 text-sm">
      <span className="bg-border h-px flex-1" />
      {t('auth.form.or')}
      <span className="bg-border h-px flex-1" />
    </div>
  )
}

/** Logo Google 4 màu theo hướng dẫn thương hiệu của Google (nút đăng nhập bằng Google). */
function GoogleLogo() {
  return (
    <svg viewBox="0 0 48 48" aria-hidden className="size-[18px]">
      <path
        fill="#FFC107"
        d="M43.6 20.5H42V20H24v8h11.3C33.7 32.7 29.2 36 24 36c-6.6 0-12-5.4-12-12s5.4-12 12-12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34 6.1 29.3 4 24 4 12.9 4 4 12.9 4 24s8.9 20 20 20 20-8.9 20-20c0-1.3-.1-2.4-.4-3.5z"
      />
      <path
        fill="#FF3D00"
        d="m6.3 14.7 6.6 4.8C14.7 15.1 19 12 24 12c3.1 0 5.8 1.2 7.9 3.1l5.7-5.7C34 6.1 29.3 4 24 4 16.3 4 9.7 8.3 6.3 14.7z"
      />
      <path
        fill="#4CAF50"
        d="M24 44c5.2 0 9.9-2 13.4-5.2l-6.2-5.2C29.2 35.1 26.7 36 24 36c-5.2 0-9.6-3.3-11.3-8l-6.5 5C9.5 39.6 16.2 44 24 44z"
      />
      <path
        fill="#1976D2"
        d="M43.6 20.5H42V20H24v8h11.3c-.8 2.2-2.2 4.2-4.1 5.6l6.2 5.2C37 39.2 44 34 44 24c0-1.3-.1-2.4-.4-3.5z"
      />
    </svg>
  )
}

export function GoogleButton({ returnTo, label }: { returnTo: string; label: string }) {
  const [pending, setPending] = useState(false)
  return (
    <button
      type="button"
      disabled={pending}
      onClick={() => {
        setPending(true)
        loginWithGoogle(returnTo).catch(() => setPending(false))
      }}
      className="bg-card border-input hover:bg-accent flex h-11 w-full items-center justify-center gap-3 rounded-sm border text-sm font-semibold transition-colors disabled:opacity-60"
    >
      {pending ? <LoaderCircle className="size-[18px] animate-spin" /> : <GoogleLogo />}
      {label}
    </button>
  )
}

/** Dòng cuối: "Chưa có tài khoản?  ĐĂNG KÝ NGAY [→]". */
export function SwitchPrompt({
  question,
  action,
  to,
}: {
  question: string
  action: string
  to: string
}) {
  return (
    <div className="mt-8 flex items-center justify-between gap-4 border-t pt-6">
      <span className="text-muted-foreground text-sm">{question}</span>
      <Link
        to={to}
        className="group hover:text-brand inline-flex items-center gap-3 text-[12px] font-bold tracking-[0.12em] uppercase"
      >
        {action}
        <span className="group-hover:bg-orange group-hover:text-ink group-hover:border-orange flex size-7 items-center justify-center rounded-sm border border-current transition-colors">
          <ArrowRight className="size-3.5" />
        </span>
      </Link>
    </div>
  )
}

/** Đếm ngược (giây) cho nút "Gửi lại mã" - tránh bấm liên tục bị Entra chặn. */
function useCountdown(seconds: number) {
  const [left, setLeft] = useState(seconds)
  useEffect(() => {
    if (left <= 0) return
    const id = setTimeout(() => setLeft((s) => s - 1), 1000)
    return () => clearTimeout(id)
  }, [left])
  return [left, () => setLeft(seconds)] as const
}

const RESEND_COOLDOWN_SECONDS = 60

type CodeFieldProps = {
  email: string
  codeLength: number
  value: string
  onChange: (code: string) => void
  onResend: () => Promise<boolean>
  disabled?: boolean
}

/** Ô nhập mã xác minh gửi qua email + nút gửi lại (có đếm ngược). */
export function CodeField({
  email,
  codeLength,
  value,
  onChange,
  onResend,
  disabled,
}: CodeFieldProps) {
  const { t } = useTranslation()
  const [left, restart] = useCountdown(RESEND_COOLDOWN_SECONDS)
  const [resending, setResending] = useState(false)
  const [resent, setResent] = useState(false)
  const maxLength = codeLength > 0 ? codeLength : 8

  return (
    <div className="space-y-3">
      <FormNotice>
        {t('auth.code.sent')} <strong className="font-semibold break-all">{email}</strong>
      </FormNotice>
      <TextField
        label={t('auth.code.label')}
        inputMode="numeric"
        autoComplete="one-time-code"
        autoFocus
        maxLength={maxLength}
        placeholder={'•'.repeat(maxLength)}
        value={value}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value.replace(/\D/g, ''))}
        className="display h-14 text-center text-2xl tracking-[0.5em]"
        aside={
          <button
            type="button"
            disabled={left > 0 || resending || disabled}
            onClick={async () => {
              setResending(true)
              const ok = await onResend()
              setResending(false)
              setResent(ok)
              if (ok) restart()
            }}
            className="text-brand disabled:text-muted-foreground text-xs font-semibold hover:underline disabled:no-underline"
          >
            {left > 0 ? t('auth.code.resendIn', { seconds: left }) : t('auth.code.resend')}
          </button>
        }
        hint={resent ? t('auth.code.resent') : t('auth.code.hint')}
      />
    </div>
  )
}
