import { Link } from '@tanstack/react-router'

export function NotFoundPage() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-3 px-4 py-12">
      <h1 className="text-title-1 font-bold text-ink">Halaman tidak ditemukan</h1>
      <p className="text-sm text-ink-muted">Alamat yang Anda buka tidak ada atau sudah dipindah.</p>
      <Link
        to="/"
        className="text-sm font-semibold text-brand-600 underline-offset-4 hover:underline"
      >
        Kembali ke status sistem
      </Link>
    </main>
  )
}
