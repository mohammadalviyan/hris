import { useInfiniteQuery } from '@tanstack/react-query'
import { ArrowRight, LoaderCircle, Lock } from 'lucide-react'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingRegion, SkeletonText } from '@/components/skeleton'
import { Button } from '@/components/ui/button'
import { isForbiddenError } from '@/features/access/forbidden'
import { formatDate, formatDateTime } from '@/lib/format'
import { cn } from '@/lib/utils'

import { Section } from './detail-ui'
import type { EmployeeDetail } from './employee-api'
import { EMPTY_VALUE } from './employee-labels'
import { historyQuery } from './employee-queries'
import type { HistoryChange, HistoryEntry } from './history-api'

/** Tab Riwayat perubahan: perubahan data karyawan dari log audit, terbaru dulu, paginasi cursor. */
export function HistoryTab({ employee }: { readonly employee: EmployeeDetail }) {
  const history = useInfiniteQuery(historyQuery(employee.id))
  const entries = history.data?.pages.flatMap((page) => page.items) ?? []

  let body: React.ReactNode
  if (history.isPending) {
    body = (
      <LoadingRegion label="Memuat riwayat perubahan">
        <SkeletonText lines={5} />
      </LoadingRegion>
    )
  } else if (history.isError && isForbiddenError(history.error)) {
    body = (
      <EmptyState
        icon={Lock}
        headingLevel={3}
        title="Riwayat perubahan tidak tersedia untuk peran Anda"
        className="py-4"
      />
    )
  } else if (history.isError && entries.length === 0) {
    body = (
      <ErrorState
        error={history.error}
        compact
        retrying={history.isFetching}
        onRetry={() => void history.refetch()}
      />
    )
  } else if (entries.length === 0) {
    body = (
      <EmptyState
        headingLevel={3}
        title="Belum ada perubahan tercatat"
        description="Perubahan data karyawan ini akan tampil di sini beserta siapa yang mengubahnya."
        className="py-4"
      />
    )
  } else {
    body = (
      <>
        <ol aria-label="Riwayat perubahan" className="flex flex-col gap-3">
          {entries.map((entry) => (
            <HistoryEntryItem key={entry.id} entry={entry} />
          ))}
        </ol>
        {history.isFetchNextPageError ? (
          <ErrorState
            error={history.error}
            compact
            title="Riwayat berikutnya belum dapat dimuat"
            onRetry={() => void history.fetchNextPage()}
          />
        ) : null}
        {history.hasNextPage ? (
          <Button
            variant="outline"
            className="self-start"
            aria-busy={history.isFetchingNextPage || undefined}
            onClick={() => {
              if (!history.isFetchingNextPage) void history.fetchNextPage()
            }}
          >
            {history.isFetchingNextPage ? (
              <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
            ) : null}
            Muat riwayat sebelumnya
          </Button>
        ) : null}
      </>
    )
  }

  return (
    <Section
      title="Riwayat perubahan"
      description="Siapa mengubah apa dan kapan. Nilai sensitif tetap tersamar."
    >
      {body}
    </Section>
  )
}

function HistoryEntryItem({ entry }: { readonly entry: HistoryEntry }) {
  return (
    <li className="flex min-w-0 flex-col gap-2 rounded-md border border-line px-3.5 py-3">
      <div className="flex flex-col gap-0.5">
        <p className="text-body font-semibold break-words text-ink">
          {entry.label}
          {entry.detail ? (
            <span className="font-normal text-ink-muted"> · {entry.detail}</span>
          ) : null}
        </p>
        <p className="text-caption text-ink-muted">
          <time dateTime={entry.at}>{formatDateTime(entry.at)}</time> · oleh {entry.actor.name}
        </p>
      </div>
      {entry.changes.length > 0 ? (
        <dl className="flex flex-col gap-1.5">
          {entry.changes.map((change) => (
            <div key={change.field} className="flex min-w-0 flex-col gap-0.5 sm:flex-row sm:gap-3">
              <dt className="text-caption font-semibold text-ink-muted sm:w-40 sm:shrink-0">
                {change.label}
              </dt>
              <dd className="flex min-w-0 flex-wrap items-center gap-1.5 text-table text-ink">
                <ChangeValue change={change} value={change.before} muted />
                <ArrowRight aria-hidden="true" className="size-3.5 shrink-0 text-ink-muted" />
                <span className="sr-only">menjadi</span>
                <ChangeValue change={change} value={change.after} />
              </dd>
            </div>
          ))}
        </dl>
      ) : null}
    </li>
  )
}

/**
 * Nilai sebelum/sesudah menurut `kind`: tanggal `YYYY-MM-DD` diformat di klien, nilai sensitif
 * sudah ter-mask dari server (tanpa tombol Tampilkan), teks tampil apa adanya.
 */
function ChangeValue({
  change,
  value,
  muted = false,
}: {
  readonly change: HistoryChange
  readonly value: string | null
  readonly muted?: boolean
}) {
  let shown = value ?? EMPTY_VALUE
  if (value !== null && change.kind === 'date') {
    try {
      shown = formatDate(value)
    } catch {
      shown = value
    }
  }
  return (
    <span
      className={cn(
        'break-words',
        muted && 'text-ink-muted',
        change.kind === 'sensitive' && 'tabular-nums',
      )}
    >
      {shown}
    </span>
  )
}
