import { AlertCircle } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { Skeleton } from '@/components/ui/skeleton'
import { ApiError } from '@/lib/http'

// Các trạng thái loading / lỗi / trống dùng chung để mọi trang hiển thị nhất quán.

export function LoadingState({ rows = 5 }: { rows?: number }) {
  return (
    <div className="space-y-2" aria-busy="true">
      {Array.from({ length: rows }, (_, i) => (
        <Skeleton key={i} className="h-9 w-full" />
      ))}
    </div>
  )
}

export function ErrorState({ error, title }: { error: unknown; title?: string }) {
  const { t } = useTranslation()
  const message = error instanceof Error ? error.message : t('errors.unknown')
  const fieldErrors = error instanceof ApiError ? error.fieldErrors : []

  return (
    <Alert variant="destructive">
      <AlertCircle />
      <AlertTitle>{title ?? t('errors.loadFailed')}</AlertTitle>
      <AlertDescription>
        <p>{message}</p>
        {fieldErrors.length > 0 && (
          <ul className="list-inside list-disc">
            {fieldErrors.map((f) => (
              <li key={f.field}>
                {f.field}: {f.message}
              </li>
            ))}
          </ul>
        )}
      </AlertDescription>
    </Alert>
  )
}

export function EmptyState({ children }: { children: ReactNode }) {
  return (
    <p className="text-muted-foreground rounded-lg border border-dashed px-3 py-10 text-center text-[13px]">
      {children}
    </p>
  )
}
