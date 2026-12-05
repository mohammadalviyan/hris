import { CircleAlert, RotateCw } from 'lucide-react'

import { ApiError } from '@/api/client'
import { Button } from '@/components/ui/button'

import { classifyAuthError } from './auth-errors'
import { linkClass } from './auth-ui-utils'

/** Halaman utama produk: host tanpa subdomain tenant, mis. `nusantara.localhost` → `localhost`. */
function productHomeUrl(): string {
  const { protocol, hostname, port } = globalThis.location
  const base = hostname.split('.').slice(1).join('.') || hostname
  return `${protocol}//${base}${port ? `:${port}` : ''}/`
}

/**
 * Error saat membaca sesi (`GET /auth/me`) sebelum halaman tampil. Subdomain yang tidak dikenal
 * dijawab 404 oleh middleware tenant di semua path `/api`, jadi 404 berarti perusahaan tidak ada.
 */
export function SessionErrorPage({
  error,
  onRetry,
}: {
  readonly error: unknown
  readonly onRetry: () => void
}) {
  if (error instanceof ApiError && error.status === 404) {
    return (
      <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-3 px-4 py-12">
        <h1 className="text-title-1 font-bold text-ink">Perusahaan tidak ditemukan</h1>
        <p className="text-sm text-ink-muted">
          Alamat {globalThis.location.host} tidak terdaftar atau sudah tidak aktif. Periksa kembali
          alamat dari email undangan atau tanyakan ke HR perusahaan Anda.
        </p>
        <a href={productHomeUrl()} className={linkClass}>
          Buka halaman utama produk
        </a>
      </main>
    )
  }

  const failure = classifyAuthError(error, 'other')
  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-4 px-4 py-12">
      <section
        role="alert"
        className="flex flex-col gap-4 rounded-lg border border-status-merah-fg/30 bg-status-merah-bg p-5 text-status-merah-fg"
      >
        <div className="flex items-start gap-3">
          <CircleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <div className="flex flex-col gap-1">
            <h1 className="text-base font-semibold">Sesi Anda belum dapat diperiksa</h1>
            <p className="text-sm">
              {failure.kind === 'network'
                ? 'Tidak dapat terhubung ke server. Periksa koneksi internet Anda, lalu coba lagi.'
                : 'Terjadi gangguan di server. Coba lagi beberapa saat lagi.'}
            </p>
          </div>
        </div>
        <Button className="self-start" onClick={onRetry}>
          <RotateCw aria-hidden="true" />
          Coba lagi
        </Button>
      </section>
    </main>
  )
}
