import { CircleAlert, CircleCheck, RotateCw } from 'lucide-react'

import { Button } from '@/components/ui/button'

import { useHealthQuery } from './use-health-query'

export function SystemStatusPage() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-6 px-4 py-12">
      <header className="flex flex-col gap-1">
        <p className="text-sm font-semibold text-brand-600">HRIS</p>
        <h1 className="text-title-1 font-bold text-ink">Status sistem</h1>
        <p className="text-sm text-ink-muted">
          Halaman ini memeriksa apakah frontend dapat menghubungi API.
        </p>
      </header>
      <HealthCard />
    </main>
  )
}

function HealthCard() {
  const health = useHealthQuery()

  if (health.isPending) {
    return (
      <section
        aria-busy="true"
        className="flex flex-col gap-3 rounded-lg border border-line bg-surface p-5"
      >
        <p role="status" className="text-sm text-ink-muted">
          Memeriksa koneksi ke API…
        </p>
        <div className="h-4 w-2/3 animate-pulse rounded bg-surface-page" />
        <div className="h-4 w-1/3 animate-pulse rounded bg-surface-page" />
      </section>
    )
  }

  if (health.isError) {
    return (
      <section
        role="alert"
        className="flex flex-col gap-4 rounded-lg border border-status-merah-fg/30 bg-status-merah-bg p-5 text-status-merah-fg"
      >
        <div className="flex items-start gap-3">
          <CircleAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
          <div className="flex flex-col gap-1">
            <h2 className="text-base font-semibold">API belum dapat dihubungi</h2>
            <p className="text-sm">
              {health.error.message}. Pastikan backend berjalan di port 8081 (
              <code className="font-mono">make dev</code>), lalu coba lagi.
            </p>
          </div>
        </div>
        <Button
          className="self-start"
          disabled={health.isFetching}
          onClick={() => void health.refetch()}
        >
          <RotateCw aria-hidden="true" className={health.isFetching ? 'animate-spin' : undefined} />
          {health.isFetching ? 'Memeriksa ulang…' : 'Periksa ulang koneksi'}
        </Button>
      </section>
    )
  }

  return (
    <section className="flex items-start gap-3 rounded-lg border border-line bg-surface p-5">
      <CircleCheck aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-status-hijau-fg" />
      <div className="flex flex-col gap-1">
        <h2 className="text-base font-semibold text-ink">API berjalan normal</h2>
        <p className="text-sm text-ink-muted">Frontend berhasil terhubung ke API.</p>
      </div>
    </section>
  )
}
