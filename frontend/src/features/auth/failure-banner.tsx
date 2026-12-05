import { Link } from '@tanstack/react-router'
import type { Ref } from 'react'

import { Button } from '@/components/ui/button'

import type { GeneralFailure } from './auth-errors'
import { Banner } from './auth-ui'
import { linkClass } from './auth-ui-utils'

export function FailureBanner({
  failure,
  onRetry,
  ref,
}: {
  readonly failure: GeneralFailure
  readonly onRetry: () => void
  readonly ref?: Ref<HTMLDivElement> | undefined
}) {
  if (failure.kind === 'session_expired') {
    return (
      <Banner tone="error" ref={ref}>
        <p>Sesi masuk Anda sudah berakhir. Masuk lagi dengan email dan password.</p>
        <Link to="/login" className={linkClass}>
          Kembali ke halaman masuk
        </Link>
      </Banner>
    )
  }
  const retry = (
    <Button type="button" variant="outline" size="sm" onClick={onRetry}>
      Coba lagi
    </Button>
  )
  if (failure.kind === 'network') {
    return (
      <Banner tone="error" ref={ref} action={retry}>
        <p>Tidak dapat terhubung ke server. Periksa koneksi internet Anda, lalu coba lagi.</p>
      </Banner>
    )
  }
  return (
    <Banner tone="error" ref={ref} action={retry}>
      <p>Terjadi gangguan di server. Coba lagi beberapa saat lagi.</p>
      {failure.requestId ? <p className="text-caption">Kode laporan: {failure.requestId}</p> : null}
    </Banner>
  )
}
