import { useQueryClient } from '@tanstack/react-query'
import { Pencil, Plus, Trash2 } from 'lucide-react'
import { type ReactNode, useId, useState } from 'react'
import type { FieldValues, UseFormReturn } from 'react-hook-form'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { Form } from '@/components/form/form'
import { SidePanel, SidePanelClose } from '@/components/side-panel'
import { useToast } from '@/components/toast-context'
import { Button } from '@/components/ui/button'

import { invalidateOrg } from './org-queries'

/**
 * Form tambah/ubah di panel samping. Simpan memanggil `onSave`; berhasil → daftar Organisasi
 * dimuat ulang, toast `savedMessage`, panel tertutup. Gagal → error di form (422 per field,
 * lainnya di ringkasan atas), isian tetap.
 */
export function OrgFormPanel<TValues extends FieldValues, TOutput extends FieldValues>({
  open,
  onClose,
  title,
  description,
  submitLabel,
  form,
  onSave,
  savedMessage,
  children,
}: {
  readonly open: boolean
  readonly onClose: () => void
  readonly title: string
  readonly description?: ReactNode
  readonly submitLabel: string
  readonly form: UseFormReturn<TValues, unknown, TOutput>
  readonly onSave: (values: TOutput) => Promise<unknown>
  readonly savedMessage: (values: TOutput) => string
  readonly children: ReactNode
}) {
  const formId = useId()
  const queryClient = useQueryClient()
  const toast = useToast()
  const submitting = form.formState.isSubmitting

  return (
    <SidePanel
      open={open}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
      title={title}
      description={description}
      dirty={form.formState.isDirty && !form.formState.isSubmitSuccessful}
      footer={
        <>
          <SidePanelClose asChild>
            <Button variant="outline">Batal</Button>
          </SidePanelClose>
          <Button type="submit" form={formId} aria-busy={submitting || undefined}>
            {submitLabel}
          </Button>
        </>
      }
    >
      <Form
        id={formId}
        form={form}
        aria-label={title}
        onSubmit={async (values) => {
          await onSave(values)
          await invalidateOrg(queryClient)
          toast.show({ message: savedMessage(values), tone: 'success' })
          onClose()
        }}
      >
        {children}
      </Form>
    </SidePanel>
  )
}

/** Tombol tambah di toolbar tab, mis. "Tambah cabang". */
export function AddButton({
  children,
  onClick,
}: {
  readonly children: ReactNode
  readonly onClick: () => void
}) {
  return (
    <Button onClick={onClick}>
      <Plus aria-hidden="true" />
      {children}
    </Button>
  )
}

/** Ubah dan Hapus per baris; nama baris ikut di label agar jelas bagi pembaca layar. */
export function RowActions({
  name,
  onEdit,
  onDelete,
  children,
}: {
  readonly name: string
  readonly onEdit: () => void
  readonly onDelete?: () => void
  /** Aksi tambahan di depan, mis. "Tambah subdepartemen". */
  readonly children?: ReactNode
}) {
  return (
    <span className="flex flex-wrap justify-end gap-1">
      {children}
      <Button variant="ghost" size="sm" aria-label={`Ubah ${name}`} onClick={onEdit}>
        <Pencil aria-hidden="true" />
        Ubah
      </Button>
      {onDelete ? (
        <Button
          variant="ghost"
          size="sm"
          aria-label={`Hapus ${name}`}
          className="text-status-merah-fg"
          onClick={onDelete}
        >
          <Trash2 aria-hidden="true" />
          Hapus
        </Button>
      ) : null}
    </span>
  )
}

/**
 * Konfirmasi hapus. Penolakan server (409: masih ada karyawan aktif) tampil di dialog apa adanya
 * dari `detail` problem+json, dan dialog tetap terbuka.
 */
export function DeleteDialog<T>({
  target,
  onClose,
  title,
  description,
  confirmLabel,
  onDelete,
  deletedMessage,
}: {
  readonly target: T | null
  readonly onClose: () => void
  readonly title: (item: T) => string
  readonly description: ReactNode
  readonly confirmLabel: string
  readonly onDelete: (item: T) => Promise<void>
  readonly deletedMessage: (item: T) => string
}) {
  const queryClient = useQueryClient()
  const toast = useToast()
  // Judul tetap tampil selama animasi tutup walau target sudah dikosongkan.
  const [last, setLast] = useState<T | null>(target)
  if (target !== null && target !== last) setLast(target)
  const item = target ?? last

  return (
    <ConfirmDialog
      open={target !== null}
      onOpenChange={(next) => {
        if (!next) onClose()
      }}
      title={item ? title(item) : ''}
      description={description}
      confirmLabel={confirmLabel}
      onConfirm={async () => {
        if (!item) return
        await onDelete(item)
        await invalidateOrg(queryClient)
        toast.show({ message: deletedMessage(item), tone: 'success' })
      }}
    />
  )
}

/** Baris atas tab: jumlah data di kiri, aksi tambah di kanan. */
export function TabToolbar({
  summary,
  action,
}: {
  readonly summary?: ReactNode
  readonly action?: ReactNode
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3">
      <p className="text-table text-ink-muted">{summary}</p>
      {action}
    </div>
  )
}
