import { useTranslation } from 'react-i18next'
import { isRouteErrorResponse, useRouteError } from 'react-router'

import { ErrorState } from '@/components/page-state'

/** Lỗi chưa bắt được khi render một route - tránh trắng trang. */
export function ErrorPage() {
  const { t } = useTranslation()
  const error = useRouteError()
  const normalized = isRouteErrorResponse(error)
    ? new Error(`${error.status} ${error.statusText}`)
    : error instanceof Error
      ? error
      : new Error(String(error))

  return (
    <div className="mx-auto max-w-2xl p-6">
      <ErrorState error={normalized} title={t('errors.generic')} />
    </div>
  )
}
