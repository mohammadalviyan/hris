import type { ReactNode } from 'react'

import { cn } from '@/lib/utils'

/**
 * Judul halaman di dalam AppShell: satu `h1` per halaman (`title-1`), keterangan opsional, dan
 * aksi utama di kanan (turun ke bawah judul di 375 px).
 */
export function PageHeader({
  title,
  description,
  actions,
  className,
}: {
  readonly title: ReactNode
  readonly description?: ReactNode
  readonly actions?: ReactNode
  readonly className?: string
}) {
  return (
    <div className={cn('flex flex-wrap items-end justify-between gap-3', className)}>
      <div className="flex min-w-0 flex-col gap-1">
        <h1 className="text-title-1 text-ink">{title}</h1>
        {description ? <p className="text-body text-ink-muted">{description}</p> : null}
      </div>
      {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
    </div>
  )
}
