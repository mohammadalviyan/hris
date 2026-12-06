import { createLink } from '@tanstack/react-router'
import { ChevronRight } from 'lucide-react'
import type { ComponentProps, ReactNode } from 'react'

import { ErrorState } from '@/components/error-state'
import { LoadingRegion, Skeleton } from '@/components/skeleton'
import { cn } from '@/lib/utils'

interface StatCardContentProps {
  readonly label: string
  /** Angka yang sudah diformat (`212/240`, `Rp3,68 M`). Selalu tabular-nums. */
  readonly value?: ReactNode
  /** Pembanding kecil, mis. "+3 vs kemarin". */
  readonly comparison?: ReactNode
  readonly loading?: boolean | undefined
  readonly error?: unknown
  readonly onRetry?: (() => void) | undefined
}

const cardClass =
  'flex min-w-0 flex-col gap-1 rounded-lg border border-line bg-surface p-4 text-ink shadow-card'

function StatCardContent({
  label,
  value,
  comparison,
  loading,
  error,
  onRetry,
  linked,
}: StatCardContentProps & { readonly linked: boolean }) {
  if (loading) {
    return (
      <LoadingRegion label={`Memuat ${label.toLowerCase()}`} className="flex flex-col gap-2">
        <span className="text-table font-medium text-ink-muted">{label}</span>
        <Skeleton className="h-8 w-24" />
        <Skeleton className="h-3 w-20" />
      </LoadingRegion>
    )
  }
  if (error !== undefined && error !== null) {
    return (
      <>
        <span className="text-table font-medium text-ink-muted">{label}</span>
        <ErrorState
          compact
          error={error}
          title="Angka belum dapat dimuat"
          {...(onRetry ? { onRetry } : {})}
        />
      </>
    )
  }
  return (
    <>
      <span className="flex items-center justify-between gap-2 text-table font-medium text-ink-muted">
        {label}
        {linked ? <ChevronRight aria-hidden="true" className="size-4 shrink-0" /> : null}
      </span>
      <span className="text-number-xl text-ink tabular-nums">{value ?? '—'}</span>
      {comparison ? <span className="text-caption text-ink-muted">{comparison}</span> : null}
    </>
  )
}

/** Kartu angka tanpa tautan (mis. saat sedang loading atau angka tidak bisa ditelusuri). */
export function StatCard({ className, ...props }: StatCardContentProps & { className?: string }) {
  return (
    <div data-slot="stat-card" className={cn(cardClass, className)}>
      <StatCardContent {...props} linked={false} />
    </div>
  )
}

function StatCardAnchor({
  label,
  value,
  comparison,
  loading,
  error,
  onRetry,
  className,
  ...props
}: StatCardContentProps & ComponentProps<'a'>) {
  return (
    <a
      data-slot="stat-card"
      {...props}
      className={cn(cardClass, 'transition-colors hover:border-brand-600', className)}
    >
      <StatCardContent
        label={label}
        value={value}
        comparison={comparison}
        loading={loading}
        error={error}
        linked
        {...(onRetry ? { onRetry } : {})}
      />
    </a>
  )
}

/**
 * Kartu angka yang menuju daftar terfilter (prinsip "setiap angka bisa ditelusuri"). Menerima
 * props tautan TanStack Router yang bertipe: `<StatCardLink to="/rekap-kehadiran" search={...}
 * label="Hadir hari ini" value="212/240" comparison="+3 vs kemarin" />`.
 */
// eslint-disable-next-line react-refresh/only-export-components -- hasil createLink adalah komponen
export const StatCardLink = createLink(StatCardAnchor)
