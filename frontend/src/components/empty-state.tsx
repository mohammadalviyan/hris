import { Inbox, type LucideIcon } from 'lucide-react'
import type { ReactNode } from 'react'

import { cn } from '@/lib/utils'

/**
 * State kosong: judul yang menjelaskan keadaan, satu kalimat penjelas, dan aksi berikutnya
 * (mis. "Tambah karyawan"). Dipakai juga untuk "Tidak ada hasil" setelah filter.
 */
export function EmptyState({
  title,
  description,
  action,
  icon: Icon = Inbox,
  headingLevel = 2,
  className,
}: {
  readonly title: string
  readonly description?: ReactNode
  /** Tombol atau tautan aksi berikutnya. */
  readonly action?: ReactNode
  readonly icon?: LucideIcon
  readonly headingLevel?: 2 | 3
  readonly className?: string
}) {
  const Heading = headingLevel === 2 ? 'h2' : 'h3'
  return (
    <div
      className={cn('flex flex-col items-center gap-3 px-4 py-8 text-center', className)}
      data-slot="empty-state"
    >
      <span className="flex size-12 items-center justify-center rounded-full bg-surface-page text-ink-muted">
        <Icon aria-hidden="true" className="size-6" />
      </span>
      <div className="flex max-w-md flex-col gap-1">
        <Heading className="text-title-2 text-ink">{title}</Heading>
        {description ? <p className="text-body text-ink-muted">{description}</p> : null}
      </div>
      {action ? <div className="flex flex-wrap justify-center gap-2">{action}</div> : null}
    </div>
  )
}
