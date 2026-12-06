import { Link } from '@tanstack/react-router'
import { Lock } from 'lucide-react'

import { EmptyState } from '@/components/empty-state'
import { Button } from '@/components/ui/button'

/**
 * Tampil bila route dibuka langsung tanpa akses (guard menu) atau API menjawab 403
 * `urn:hris:problem:forbidden`. Tidak memuat data apa pun dari modul yang ditolak. Dirender di
 * dalam AppShell (error boundary route), jadi tidak memakai `<main>` sendiri.
 */
export function NoAccessPage() {
  return (
    <div className="rounded-lg border border-line bg-surface shadow-card">
      <EmptyState
        icon={Lock}
        headingLevel={2}
        title="Tidak punya akses"
        description="Halaman ini tidak tersedia untuk peran Anda. Bila Anda memerlukannya untuk pekerjaan, minta Super Admin perusahaan Anda menambahkan akses."
        action={
          <Button asChild variant="outline">
            <Link to="/">Kembali ke beranda</Link>
          </Button>
        }
      />
    </div>
  )
}
