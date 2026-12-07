import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { FileClock, Trash2 } from 'lucide-react'
import { useState } from 'react'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { SidePanel } from '@/components/side-panel'
import { Button } from '@/components/ui/button'
import { formatDate, formatDateTime } from '@/lib/format'

import { type DraftSummary, draftClient, draftKeys, draftListQuery } from './draft-api'
import { ALL_STEPS } from './employee-form-values'

/**
 * "Draf tersimpan": draf tambah karyawan milik pengguna, terbaru dulu, dengan Lanjutkan
 * (`/karyawan/baru?draf=<id>`) dan Hapus. Jumlah draf tampil di tombol bila sudah dimuat.
 * `hideWhenEmpty` (K01): tombol hanya tampil bila ada draf, atau panelnya sedang terbuka.
 */
export function DraftsButton({
  currentDraftId,
  hideWhenEmpty = false,
}: {
  readonly currentDraftId?: string | undefined
  readonly hideWhenEmpty?: boolean
}) {
  const [open, setOpen] = useState(false)
  const drafts = useQuery({ ...draftListQuery, throwOnError: false })
  const count = drafts.data?.length ?? 0
  if (hideWhenEmpty && count === 0 && !open) return null

  return (
    <>
      <Button
        variant="outline"
        onClick={() => {
          setOpen(true)
        }}
      >
        <FileClock aria-hidden="true" />
        Draf tersimpan{count > 0 ? ` (${count})` : ''}
      </Button>
      <SidePanel
        open={open}
        onOpenChange={setOpen}
        title="Draf tersimpan"
        description="Draf tambah karyawan yang Anda simpan. Draf terhapus setelah karyawannya disimpan, atau 30 hari setelah terakhir disimpan."
        loading={drafts.isPending}
        error={drafts.error ?? undefined}
        onRetry={() => void drafts.refetch()}
        {...(drafts.data?.length === 0
          ? {
              empty: {
                title: 'Belum ada draf',
                description:
                  'Tekan "Simpan draf" di form tambah karyawan untuk melanjutkannya nanti.',
              },
            }
          : {})}
      >
        <ul className="flex flex-col gap-2">
          {(drafts.data ?? []).map((draft) => (
            <DraftItem
              key={draft.id}
              draft={draft}
              current={draft.id === currentDraftId}
              onOpen={() => {
                setOpen(false)
              }}
            />
          ))}
        </ul>
      </SidePanel>
    </>
  )
}

function DraftItem({
  draft,
  current,
  onOpen,
}: {
  readonly draft: DraftSummary
  readonly current: boolean
  readonly onOpen: () => void
}) {
  const queryClient = useQueryClient()
  const step = ALL_STEPS.find((item) => item.id === draft.step)
  return (
    <li className="flex flex-wrap items-center justify-between gap-2 rounded-md border border-line p-3">
      <div className="flex min-w-0 flex-col gap-0.5">
        <span className="font-semibold break-words text-ink">
          {draft.label}
          {current ? <span className="font-normal text-ink-muted"> (sedang dibuka)</span> : null}
        </span>
        <span className="text-table text-ink-muted">
          {step ? `Langkah ${step.label}` : 'Langkah pertama'} · diubah{' '}
          {formatDateTime(draft.updated_at)}
        </span>
        <span className="text-table text-ink-muted">
          Terhapus otomatis {formatDate(draft.expires_at)}
        </span>
      </div>
      <div className="flex items-center gap-2">
        {current ? null : (
          <Button asChild size="sm" variant="outline">
            <Link to="/karyawan/baru" search={{ draf: draft.id }} onClick={onOpen}>
              Lanjutkan
            </Link>
          </Button>
        )}
        <ConfirmDialog
          trigger={
            <Button size="sm" variant="ghost" aria-label={`Hapus draf ${draft.label}`}>
              <Trash2 aria-hidden="true" />
            </Button>
          }
          title={`Hapus draf ${draft.label}?`}
          description="Isian draf ini hilang permanen. Karyawan yang sudah disimpan tidak terpengaruh."
          confirmLabel="Hapus draf"
          onConfirm={async () => {
            await draftClient.remove(draft.id)
            queryClient.removeQueries({ queryKey: draftKeys.detail(draft.id) })
            await queryClient.invalidateQueries({ queryKey: draftKeys.list })
          }}
        />
      </div>
    </li>
  )
}
