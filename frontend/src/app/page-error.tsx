import { useQueryErrorResetBoundary } from '@tanstack/react-query'
import { type ErrorComponentProps, useRouter } from '@tanstack/react-router'

import { ErrorState } from '@/components/error-state'
import { isForbiddenError } from '@/features/access/forbidden'
import { NoAccessPage } from '@/features/access/no-access-page'

/**
 * Error halaman di balik login (`defaultErrorComponent` router), dirender di dalam AppShell.
 * Penolakan hak akses dari guard route atau API 403 tampil sebagai "Tidak punya akses", bukan
 * error umum.
 */
export function PageError({ error, reset }: ErrorComponentProps) {
  const router = useRouter()
  const queryReset = useQueryErrorResetBoundary()

  if (isForbiddenError(error)) {
    return <NoAccessPage />
  }

  return (
    <div className="rounded-lg border border-line bg-surface shadow-card">
      <ErrorState
        error={error}
        title="Halaman belum dapat dimuat"
        onRetry={() => {
          queryReset.reset()
          reset()
          void router.invalidate()
        }}
      />
    </div>
  )
}
