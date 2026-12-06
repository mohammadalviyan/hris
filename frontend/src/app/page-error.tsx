import { useQueryErrorResetBoundary } from '@tanstack/react-query'
import { type ErrorComponentProps, useRouter } from '@tanstack/react-router'
import { CircleAlert, RotateCw } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { isForbiddenError } from '@/features/access/forbidden'
import { NoAccessPage } from '@/features/access/no-access-page'

/**
 * Error halaman di balik login (`defaultErrorComponent` router). Penolakan hak akses dari guard
 * route atau API 403 tampil sebagai "Tidak punya akses", bukan error umum.
 */
export function PageError({ error, reset }: ErrorComponentProps) {
  const router = useRouter()
  const queryReset = useQueryErrorResetBoundary()

  if (isForbiddenError(error)) {
    return <NoAccessPage />
  }

  const offline =
    error instanceof TypeError || (error instanceof DOMException && error.name === 'TimeoutError')
  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-4 px-4 py-12">
      <section
        role="alert"
        className="flex flex-col gap-4 rounded-lg border border-status-merah-fg/30 bg-status-merah-bg p-5 text-status-merah-fg"
      >
        <div className="flex items-start gap-3">
          <CircleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <div className="flex flex-col gap-1">
            <h1 className="text-base font-semibold">Halaman belum dapat dimuat</h1>
            <p className="text-sm">
              {offline
                ? 'Tidak dapat terhubung ke server. Periksa koneksi internet Anda, lalu coba lagi.'
                : 'Terjadi gangguan di server. Coba lagi beberapa saat lagi.'}
            </p>
          </div>
        </div>
        <Button
          className="self-start"
          onClick={() => {
            queryReset.reset()
            reset()
            void router.invalidate()
          }}
        >
          <RotateCw aria-hidden="true" />
          Coba lagi
        </Button>
      </section>
    </main>
  )
}
