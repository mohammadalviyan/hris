/** Potongan tampilan bersama tab K02: kartu bagian, daftar label–nilai, state query, badge berlaku. */
import type { UseQueryResult } from '@tanstack/react-query'
import type { ReactNode } from 'react'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingRegion, SkeletonText } from '@/components/skeleton'
import { StatusBadge } from '@/components/status-badge'
import { cn } from '@/lib/utils'

import { EMPTY_VALUE, todayIso } from './employee-labels'

/** Kartu satu bagian tab dengan judul `h2` dan aksi opsional di kanan. */
export function Section({
  title,
  description,
  actions,
  children,
  className,
}: {
  readonly title: string
  readonly description?: ReactNode
  readonly actions?: ReactNode
  readonly children: ReactNode
  readonly className?: string
}) {
  return (
    <section
      aria-label={title}
      className={cn(
        'flex min-w-0 flex-col rounded-lg border border-line bg-surface shadow-card',
        className,
      )}
    >
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-line px-4 py-3 sm:px-5">
        <div className="flex min-w-0 flex-col gap-0.5">
          <h2 className="text-title-2 text-ink">{title}</h2>
          {description ? <p className="text-table text-ink-muted">{description}</p> : null}
        </div>
        {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
      </div>
      <div className="flex min-w-0 flex-col gap-4 px-4 py-4 sm:px-5">{children}</div>
    </section>
  )
}

export interface DetailItem {
  readonly label: string
  readonly value: ReactNode
  /** Memenuhi dua kolom (mis. alamat). */
  readonly wide?: boolean
}

/** Daftar label–nilai: satu kolom di 375 px, dua kolom mulai `sm`. */
export function DetailList({
  items,
  className,
}: {
  readonly items: readonly DetailItem[]
  readonly className?: string
}) {
  return (
    <dl className={cn('grid min-w-0 grid-cols-1 gap-x-6 gap-y-3 sm:grid-cols-2', className)}>
      {items.map((item) => (
        <div
          key={item.label}
          className={cn('flex min-w-0 flex-col gap-0.5', item.wide && 'sm:col-span-2')}
        >
          <dt className="text-caption font-semibold text-ink-muted">{item.label}</dt>
          <dd className="text-body break-words text-ink">{item.value ?? EMPTY_VALUE}</dd>
        </div>
      ))}
    </dl>
  )
}

/**
 * Isi bagian yang dimuat lewat query: kerangka saat memuat, error dengan Coba lagi, lalu isi.
 * `isEmpty` + `empty` menampilkan state kosong.
 */
export function QueryContent<T>({
  query,
  label,
  isEmpty,
  empty,
  children,
}: {
  readonly query: Pick<UseQueryResult<T>, 'data' | 'error' | 'isPending' | 'isFetching' | 'refetch'>
  /** Untuk pembaca layar saat memuat, mis. "Memuat riwayat jabatan". */
  readonly label: string
  readonly isEmpty?: (data: T) => boolean
  readonly empty?: {
    readonly title: string
    readonly description?: ReactNode
    readonly action?: ReactNode
  }
  readonly children: (data: T) => ReactNode
}) {
  if (query.isPending) {
    return (
      <LoadingRegion label={label}>
        <SkeletonText lines={4} />
      </LoadingRegion>
    )
  }
  if (query.error !== null || query.data === undefined) {
    return (
      <ErrorState
        error={query.error}
        compact
        retrying={query.isFetching}
        onRetry={() => void query.refetch()}
      />
    )
  }
  if (empty && isEmpty?.(query.data)) {
    return (
      <EmptyState
        headingLevel={3}
        title={empty.title}
        description={empty.description}
        action={empty.action}
        className="py-4"
      />
    )
  }
  return <>{children(query.data)}</>
}

/** Status baris effective-dated: berlaku hari ini, akan berlaku, atau sudah lewat. */
export function EffectiveBadge({
  isCurrent,
  effectiveFrom,
}: {
  readonly isCurrent: boolean
  readonly effectiveFrom: string
}) {
  if (isCurrent) return <StatusBadge tone="hijau">Berlaku</StatusBadge>
  if (effectiveFrom > todayIso()) return <StatusBadge tone="biru">Akan berlaku</StatusBadge>
  return <StatusBadge tone="abu">Sudah lewat</StatusBadge>
}

/** Daftar riwayat bertanggal (jabatan, kontrak, gaji): kartu bertumpuk, tanpa gulir samping. */
export function HistoryList({
  label,
  children,
}: {
  readonly label: string
  readonly children: ReactNode
}) {
  return (
    <ol aria-label={label} className="flex flex-col gap-3">
      {children}
    </ol>
  )
}

export function HistoryItem({
  title,
  badge,
  children,
}: {
  readonly title: ReactNode
  readonly badge?: ReactNode
  readonly children?: ReactNode
}) {
  return (
    <li className="flex min-w-0 flex-col gap-2 rounded-md border border-line px-3.5 py-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <p className="min-w-0 text-body font-semibold break-words text-ink">{title}</p>
        {badge}
      </div>
      {children}
    </li>
  )
}
