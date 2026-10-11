import { Loader2 } from 'lucide-react'
import { useState, type FormEvent, type ReactNode } from 'react'
import { useTranslation } from 'react-i18next'
import { Link } from 'react-router'

import { ErrorState, LoadingState } from '@/components/page-state'
import { Avatar, AvatarFallback, AvatarImage } from '@/components/ui/avatar'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { useCurrentUser } from '@/features/auth'
import {
  avatarUrl,
  useProfile,
  useUpdateProfile,
  UserAvatar,
  type Profile,
  type ProfileUpdate,
} from '@/features/profile'
import { useWatchlist } from '@/features/watchlist'
import { ApiError } from '@/lib/http'
import { useLanguage } from '@/lib/i18n'
import { cn } from '@/lib/utils'

// Các trường sửa được của form (chuỗi để gắn thẳng vào input / select; '' = chưa điền)
type FormState = {
  displayName: string
  city: string
  investmentMarket: string
  investmentExperience: string
  riskAppetite: string
  gender: string
  birthYear: string
  emailOptIn: boolean
  avatarId: string
}

const toForm = (p: Profile): FormState => ({
  displayName: p.displayName,
  city: p.city,
  investmentMarket: p.investmentMarket,
  investmentExperience: p.investmentExperience,
  riskAppetite: p.riskAppetite,
  gender: p.gender,
  birthYear: p.birthYear ? String(p.birthYear) : '',
  emailOptIn: p.emailOptIn ?? false,
  avatarId: p.avatarId,
})

/** Chỉ gửi những trường đã đổi so với hồ sơ đang có. */
function diff(before: FormState, after: FormState): ProfileUpdate {
  const out: ProfileUpdate = {}
  for (const key of [
    'displayName',
    'city',
    'investmentMarket',
    'investmentExperience',
    'riskAppetite',
    'gender',
    'avatarId',
  ] as const) {
    if (before[key] !== after[key]) out[key] = after[key]
  }
  if (before.birthYear !== after.birthYear) out.birthYear = Number(after.birthYear) || 0
  if (before.emailOptIn !== after.emailOptIn) out.emailOptIn = after.emailOptIn
  return out
}

// Năm sinh chọn được: 1900 .. (năm nay - 13) - tính 1 lần khi nạp trang, không tính lại mỗi lần render
const MAX_BIRTH_YEAR = new Date().getFullYear() - 13
const BIRTH_YEARS = Array.from({ length: MAX_BIRTH_YEAR - 1900 + 1 }, (_, i) => MAX_BIRTH_YEAR - i)

export function AccountPage() {
  const { hasRole } = useCurrentUser()
  const profile = useProfile(hasRole('user'))

  if (profile.isPending) return <LoadingState />
  if (profile.error) return <ErrorState error={profile.error} />
  // key: hồ sơ mới từ server (sau khi lưu) thì dựng lại form từ giá trị mới
  return <AccountForm key={JSON.stringify(toForm(profile.data))} profile={profile.data} />
}

function AccountForm({ profile }: { profile: Profile }) {
  const { t } = useTranslation()
  const { intlLocale } = useLanguage()
  const { roles } = useCurrentUser()
  const { data: watchlist = [] } = useWatchlist()
  const update = useUpdateProfile()
  const initial = toForm(profile)
  const [form, setForm] = useState(initial)
  const changes = diff(initial, form)
  const dirty = Object.keys(changes).length > 0
  const set = <K extends keyof FormState>(key: K, value: FormState[K]) =>
    setForm((f) => ({ ...f, [key]: value }))
  const fieldError = (field: string) =>
    update.error instanceof ApiError
      ? update.error.fieldErrors.find((e) => e.field === field)?.message
      : undefined

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (dirty) update.mutate(changes)
  }
  const o = profile.options

  return (
    <form onSubmit={submit} className="mx-auto max-w-3xl space-y-6">
      <div className="flex items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold tracking-tight">{t('account.title')}</h1>
        </div>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>{t('account.sections.profile')}</CardTitle>
        </CardHeader>
        <CardContent className="flex flex-col gap-6 sm:flex-row">
          <UserAvatar
            name={form.displayName || profile.displayName}
            email={profile.email}
            avatarId={form.avatarId}
            size={192}
            className="size-24 self-center sm:self-start"
            fallbackClassName="text-2xl"
          />
          <dl className="grid flex-1 grid-cols-1 gap-x-4 gap-y-4 text-sm sm:grid-cols-[9rem_1fr]">
            <Field label={t('account.displayName')} htmlFor="displayName">
              <Input
                id="displayName"
                value={form.displayName}
                maxLength={64}
                onChange={(e) => set('displayName', e.target.value)}
              />
              <FieldError message={fieldError('displayName')} />
            </Field>
            <Field label={t('account.email')}>{profile.email || '—'}</Field>
            <Field label={t('account.signIn')}>
              <div className="flex gap-1.5">
                {profile.signInMethods.map((m) => (
                  <Badge key={m} variant="secondary">
                    {t(`account.signInMethod.${m}`, { defaultValue: m })}
                  </Badge>
                ))}
              </div>
            </Field>
            {profile.createdAt && (
              <Field label={t('account.createdAt')}>
                {new Intl.DateTimeFormat(intlLocale, { dateStyle: 'long' }).format(
                  new Date(profile.createdAt),
                )}
              </Field>
            )}
          </dl>
        </CardContent>
        <CardContent>
          <AvatarPicker
            name={form.displayName || profile.displayName}
            email={profile.email}
            value={form.avatarId}
            avatars={profile.options.avatars}
            onChange={(id) => set('avatarId', id)}
          />
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t('account.sections.investing')}</CardTitle>
          <CardDescription>{t('account.sections.investingHint')}</CardDescription>
        </CardHeader>
        <CardContent>
          <dl className="grid grid-cols-1 gap-x-4 gap-y-4 text-sm sm:grid-cols-[9rem_1fr]">
            <Field label={t('account.market')} htmlFor="market">
              <ChoiceSelect
                id="market"
                value={form.investmentMarket}
                onChange={(v) => set('investmentMarket', v)}
                options={o.markets.map((v) => [v, t(`account.marketOption.${v}`)])}
              />
            </Field>
            <Field label={t('account.experience')} htmlFor="experience">
              <ChoiceSelect
                id="experience"
                value={form.investmentExperience}
                onChange={(v) => set('investmentExperience', v)}
                options={o.experiences.map((v) => [v, t(`account.experienceOption.${v}`)])}
              />
            </Field>
            <Field label={t('account.risk')} htmlFor="risk">
              <ChoiceSelect
                id="risk"
                value={form.riskAppetite}
                onChange={(v) => set('riskAppetite', v)}
                options={o.risks.map((v) => [v, t(`account.riskOption.${v}`)])}
              />
            </Field>
            <Field label={t('account.emailOptIn')} htmlFor="emailOptIn">
              <label className="flex items-center gap-2">
                <input
                  id="emailOptIn"
                  type="checkbox"
                  className="accent-brand size-4"
                  checked={form.emailOptIn}
                  onChange={(e) => set('emailOptIn', e.target.checked)}
                />
                <span className="text-muted-foreground">{t('account.emailOptInHint')}</span>
              </label>
            </Field>
          </dl>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t('account.sections.about')}</CardTitle>
          <CardDescription>{t('account.sections.aboutHint')}</CardDescription>
        </CardHeader>
        <CardContent>
          <dl className="grid grid-cols-1 gap-x-4 gap-y-4 text-sm sm:grid-cols-[9rem_1fr]">
            <Field label={t('account.birthYear')} htmlFor="birthYear">
              <ChoiceSelect
                id="birthYear"
                value={form.birthYear}
                onChange={(v) => set('birthYear', v)}
                options={BIRTH_YEARS.map((y) => [String(y), String(y)])}
              />
              <FieldError message={fieldError('birthYear')} />
            </Field>
            <Field label={t('account.gender')} htmlFor="gender">
              <ChoiceSelect
                id="gender"
                value={form.gender}
                onChange={(v) => set('gender', v)}
                options={o.genders.map((v) => [v, t(`account.genderOption.${v}`)])}
              />
            </Field>
            <Field label={t('account.city')} htmlFor="city">
              <ChoiceSelect
                id="city"
                value={form.city}
                onChange={(v) => set('city', v)}
                options={o.provinces.map((p) => [p, p])}
              />
            </Field>
          </dl>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <CardTitle>{t('account.sections.system')}</CardTitle>
        </CardHeader>
        <CardContent>
          <dl className="grid grid-cols-1 gap-x-4 gap-y-4 text-sm sm:grid-cols-[9rem_1fr]">
            <Field label={t('account.roles')}>
              <div className="flex gap-2">
                {roles.map((r) => (
                  <Badge key={r} variant={r === 'admin' ? 'default' : 'secondary'}>
                    {t(`account.role.${r}`)}
                  </Badge>
                ))}
              </div>
            </Field>
            <Field label={t('account.watchlist')}>
              <Link to="/" className="text-brand hover:underline">
                {t('account.watchlistCount', { count: watchlist.length })}
              </Link>
            </Field>
          </dl>
        </CardContent>
      </Card>

      {/* Thanh lưu bám đáy màn hình khi có thay đổi chưa lưu */}
      <div className="bg-background/90 sticky bottom-0 -mx-4 flex items-center justify-end gap-3 border-t px-4 py-3 backdrop-blur">
        {update.error && <p className="text-destructive mr-auto text-sm">{update.error.message}</p>}
        {update.isSuccess && !dirty && (
          <p className="text-muted-foreground mr-auto text-sm">{t('account.saved')}</p>
        )}
        <Button type="button" variant="ghost" disabled={!dirty} onClick={() => setForm(initial)}>
          {t('account.reset')}
        </Button>
        <Button type="submit" disabled={!dirty || update.isPending}>
          {update.isPending && <Loader2 className="animate-spin" />}
          {t('account.save')}
        </Button>
      </div>
    </form>
  )
}

/**
 * Chọn 1 trong các avatar mặc định (lưu mã avatar trên Entra khi bấm Lưu). "Không dùng" -> Gravatar theo email
 * nếu có, không thì chữ cái đầu của tên.
 */
function AvatarPicker({
  name,
  email,
  value,
  avatars,
  onChange,
}: {
  name: string
  email: string
  value: string
  avatars: string[]
  onChange: (id: string) => void
}) {
  const { t } = useTranslation()
  const choices = ['', ...avatars]

  return (
    <div className="border-t pt-5">
      <p className="text-muted-foreground mb-3 text-sm">{t('account.chooseAvatar')}</p>
      <div
        className="grid grid-cols-6 gap-2 sm:grid-cols-8"
        role="radiogroup"
        aria-label={t('account.chooseAvatar')}
      >
        {choices.map((id) => {
          const selected = id === value
          return (
            <button
              key={id || 'none'}
              type="button"
              role="radio"
              aria-checked={selected}
              title={id ? id : t('account.noAvatar')}
              onClick={() => onChange(id)}
              className={cn(
                'focus-visible:ring-ring/50 rounded-full p-0.5 transition outline-none focus-visible:ring-[3px]',
                selected ? 'ring-brand ring-2' : 'hover:ring-input ring-1 ring-transparent',
              )}
            >
              {id ? (
                <Avatar className="size-11">
                  <AvatarImage src={avatarUrl(id)} alt={id} />
                  <AvatarFallback className="text-xs">{id.slice(-2)}</AvatarFallback>
                </Avatar>
              ) : (
                // "Không dùng": xem trước đúng ảnh sẽ hiện (Gravatar / chữ cái đầu)
                <UserAvatar
                  name={name}
                  email={email}
                  size={88}
                  className="size-11"
                  fallbackClassName="text-xs"
                />
              )}
            </button>
          )
        })}
      </div>
    </div>
  )
}

function Field({
  label,
  htmlFor,
  children,
}: {
  label: string
  htmlFor?: string
  children: ReactNode
}) {
  return (
    <>
      <dt className="text-muted-foreground pt-2">
        {htmlFor ? <label htmlFor={htmlFor}>{label}</label> : label}
      </dt>
      <dd className="min-w-0 sm:pt-2 [&:has(input,select)]:pt-0">{children}</dd>
    </>
  )
}

function FieldError({ message }: { message?: string }) {
  return message ? <p className="text-destructive mt-1 text-xs">{message}</p> : null
}

// Radix Select không cho giá trị rỗng -> dùng giá trị đại diện cho "Chưa chọn"
const NONE = '__none'

/** Ô chọn cùng phong cách giao diện (radix Select); '' = "Chưa chọn" (xoá giá trị trên Entra khi lưu). */
function ChoiceSelect({
  id,
  value,
  onChange,
  options,
}: {
  id: string
  value: string
  onChange: (value: string) => void
  options: [value: string, label: string][]
}) {
  const { t } = useTranslation()
  return (
    <Select value={value || NONE} onValueChange={(v) => onChange(v === NONE ? '' : v)}>
      <SelectTrigger id={id} className="max-w-xs">
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value={NONE} className="text-muted-foreground">
          {t('account.notSet')}
        </SelectItem>
        {options.map(([v, label]) => (
          <SelectItem key={v} value={v}>
            {label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
