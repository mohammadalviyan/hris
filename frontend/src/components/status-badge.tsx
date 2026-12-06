import type { ReactNode } from 'react'

import { cn } from '@/lib/utils'

/** Arti warna status (docs/design/README.md#warna). Warna tidak pernah tampil tanpa teks. */
export type StatusTone = 'kuning' | 'hijau' | 'merah' | 'abu' | 'biru' | 'ungu'

/** Status umum dengan label baku dari spesifikasi (docs/09-ui-spec.md, Badge status). */
export type CommonStatus = 'pending' | 'approved' | 'rejected' | 'draft' | 'locked'

const COMMON: Readonly<Record<CommonStatus, { label: string; tone: StatusTone }>> = {
  pending: { label: 'Menunggu', tone: 'kuning' },
  approved: { label: 'Disetujui', tone: 'hijau' },
  rejected: { label: 'Ditolak', tone: 'merah' },
  draft: { label: 'Draf', tone: 'abu' },
  locked: { label: 'Dikunci', tone: 'biru' },
}

const toneClass: Record<StatusTone, string> = {
  kuning: 'bg-status-kuning-bg text-status-kuning-fg',
  hijau: 'bg-status-hijau-bg text-status-hijau-fg',
  merah: 'bg-status-merah-bg text-status-merah-fg',
  abu: 'bg-status-abu-bg text-status-abu-fg',
  biru: 'bg-status-biru-bg text-status-biru-fg',
  ungu: 'bg-status-ungu-bg text-status-ungu-fg',
}

type StatusBadgeProps =
  | { readonly status: CommonStatus; readonly tone?: never; readonly children?: never }
  | { readonly status?: never; readonly tone: StatusTone; readonly children: ReactNode }

/**
 * Badge status: titik + teks + warna. `<StatusBadge status="pending" />` untuk status baku,
 * `<StatusBadge tone="hijau">Aktif</StatusBadge>` untuk status modul lain.
 */
export function StatusBadge(props: StatusBadgeProps & { readonly className?: string }) {
  const { label, tone } = props.status
    ? COMMON[props.status]
    : { label: props.children, tone: props.tone }
  return (
    <span
      data-slot="status-badge"
      data-tone={tone}
      className={cn(
        'inline-flex h-6 items-center gap-1.5 rounded-full px-2.5 text-caption font-semibold whitespace-nowrap',
        toneClass[tone],
        props.className,
      )}
    >
      <span aria-hidden="true" className="size-1.5 shrink-0 rounded-full bg-current" />
      {label}
    </span>
  )
}
