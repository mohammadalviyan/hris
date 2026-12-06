import { Link } from '@tanstack/react-router'
import { Lock } from 'lucide-react'

import { linkClass } from '@/features/auth/auth-ui-utils'

/**
 * Tampil bila route dibuka langsung tanpa akses (guard menu) atau API menjawab 403
 * `urn:hris:problem:forbidden`. Tidak memuat data apa pun dari modul yang ditolak.
 */
export function NoAccessPage() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-3 px-4 py-12">
      <Lock aria-hidden="true" className="size-6 text-ink-muted" />
      <h1 className="text-title-1 font-bold text-ink">Tidak punya akses</h1>
      <p className="text-sm text-ink-muted">
        Halaman ini tidak tersedia untuk peran Anda. Bila Anda memerlukannya untuk pekerjaan, minta
        Super Admin perusahaan Anda menambahkan akses.
      </p>
      <Link to="/" className={linkClass}>
        Kembali ke beranda
      </Link>
    </main>
  )
}
