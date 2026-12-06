import { CircleAlert, RotateCw } from 'lucide-react'
import type { ReactNode } from 'react'

import { Button } from '@/components/ui/button'
import { describeError } from '@/lib/errors'
import { cn } from '@/lib/utils'

/**
 * Error memuat data di dalam container (tabel, kartu, panel): apa yang terjadi + Coba lagi.
 * Input pengguna di sekitarnya tidak dibuang. Untuk error seluruh halaman pakai error boundary
 * route (`app/page-error.tsx`).
 */
export function ErrorState({
  error,
  title = 'Data belum dapat dimuat',
  description,
  onRetry,
  retrying = false,
  compact = false,
  className,
}: {
  readonly error?: unknown
  readonly title?: string
  /** Mengganti pesan bawaan dari `describeError(error)`. */
  readonly description?: ReactNode
  readonly onRetry?: () => void
  readonly retrying?: boolean
  /** Versi satu baris untuk kartu kecil. */
  readonly compact?: boolean
  readonly className?: string
}) {
  const message = description ?? describeError(error).message
  return (
    <div
      role="alert"
      data-slot="error-state"
      className={cn(
        'flex gap-3 text-status-merah-fg',
        compact ? 'items-start' : 'flex-col items-center px-4 py-8 text-center',
        className,
      )}
    >
      <CircleAlert
        aria-hidden="true"
        className={cn('shrink-0', compact ? 'mt-0.5 size-4' : 'size-6')}
      />
      <div className={cn('flex flex-col gap-1', compact ? '' : 'max-w-md')}>
        <p className={cn('font-semibold', compact ? 'text-table' : 'text-title-2')}>{title}</p>
        <p className={cn(compact ? 'text-caption' : 'text-body', 'text-ink-muted')}>{message}</p>
        {compact && onRetry ? (
          <RetryButton
            onRetry={onRetry}
            retrying={retrying}
            className="mt-1 self-start"
            size="sm"
          />
        ) : null}
      </div>
      {!compact && onRetry ? <RetryButton onRetry={onRetry} retrying={retrying} /> : null}
    </div>
  )
}

function RetryButton({
  onRetry,
  retrying,
  className,
  size = 'default',
}: {
  readonly onRetry: () => void
  readonly retrying: boolean
  readonly className?: string
  readonly size?: 'default' | 'sm'
}) {
  return (
    <Button
      variant="outline"
      size={size}
      className={className}
      aria-busy={retrying || undefined}
      onClick={() => {
        if (!retrying) onRetry()
      }}
    >
      <RotateCw aria-hidden="true" className={retrying ? 'motion-safe:animate-spin' : undefined} />
      Coba lagi
    </Button>
  )
}
