import { X } from 'lucide-react'
import { type ReactNode, useRef, useState } from 'react'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingRegion, SkeletonText } from '@/components/skeleton'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from '@/components/ui/dialog'
import { cn } from '@/lib/utils'

/** Tombol di footer panel yang menutup panel lewat jalur yang sama dengan Esc (cek perubahan). */
export const SidePanelClose = DialogClose

/**
 * Panel samping kanan (C02, C03, C04, T03): form atau detail tanpa meninggalkan halaman.
 * Fokus terkunci di panel dan kembali ke pemicu saat ditutup (Radix Dialog). Bila `dirty`,
 * menutup (Esc, klik luar, tombol tutup, `SidePanelClose`) menanyakan dulu: simpan perubahan
 * (bila `onSave` ada), buang perubahan, atau lanjut mengisi. Di 375 px panel memenuhi layar.
 */
export function SidePanel({
  open,
  onOpenChange,
  title,
  description,
  children,
  footer,
  dirty = false,
  onSave,
  saveLabel = 'Simpan perubahan',
  loading = false,
  error,
  onRetry,
  empty,
  className,
}: {
  readonly open: boolean
  readonly onOpenChange: (open: boolean) => void
  readonly title: string
  readonly description?: ReactNode
  readonly children?: ReactNode
  /** Tombol aksi di bawah, mis. `<SidePanelClose asChild><Button variant="outline">Batal</Button></SidePanelClose>`. */
  readonly footer?: ReactNode
  /** Ada perubahan yang belum disimpan. */
  readonly dirty?: boolean
  /** Simpan dari pertanyaan saat menutup; panel tertutup bila berhasil. */
  readonly onSave?: () => Promise<void>
  readonly saveLabel?: string
  readonly loading?: boolean
  readonly error?: unknown
  readonly onRetry?: () => void
  /** Isi kosong, mis. data tidak ditemukan; menggantikan `children`. */
  readonly empty?: { readonly title: string; readonly description?: string }
  readonly className?: string
}) {
  const [confirmClose, setConfirmClose] = useState(false)
  // Pemicu panel sering berada di luar komponen ini (tombol di halaman), jadi elemen yang fokus
  // saat panel dibuka dicatat sendiri lalu difokuskan lagi saat panel ditutup.
  const returnFocus = useRef<HTMLElement | null>(null)

  const requestOpenChange = (next: boolean) => {
    if (!next && dirty) {
      setConfirmClose(true)
      return
    }
    onOpenChange(next)
  }

  let body: ReactNode = children
  if (loading) {
    body = (
      <LoadingRegion label={`Memuat ${title.toLowerCase()}`}>
        <SkeletonText lines={5} />
      </LoadingRegion>
    )
  } else if (error !== undefined && error !== null) {
    body = <ErrorState error={error} {...(onRetry ? { onRetry } : {})} />
  } else if (empty) {
    body = <EmptyState title={empty.title} description={empty.description} headingLevel={3} />
  }

  return (
    <>
      <Dialog open={open} onOpenChange={requestOpenChange}>
        <DialogContent
          data-slot="side-panel"
          className={cn(
            'top-0 right-0 left-auto h-dvh max-h-dvh w-full max-w-panel translate-x-0 translate-y-0 rounded-none border-l border-line shadow-panel',
            'data-[state=open]:slide-in-from-right sm:w-panel',
            className,
          )}
          {...(description ? {} : { 'aria-describedby': undefined })}
          onOpenAutoFocus={() => {
            returnFocus.current =
              document.activeElement instanceof HTMLElement ? document.activeElement : null
          }}
          onCloseAutoFocus={(event) => {
            const target = returnFocus.current
            if (target?.isConnected) {
              event.preventDefault()
              target.focus()
            }
          }}
        >
          <div className="flex items-start justify-between gap-3 border-b border-line px-5 py-4">
            <div className="flex min-w-0 flex-col gap-1">
              <DialogTitle>{title}</DialogTitle>
              {description ? <DialogDescription>{description}</DialogDescription> : null}
            </div>
            <DialogClose
              aria-label="Tutup panel"
              className="-mr-2 flex size-control-md shrink-0 cursor-pointer items-center justify-center rounded-md text-ink-muted hover:bg-surface-page hover:text-ink"
            >
              <X aria-hidden="true" className="size-5" />
            </DialogClose>
          </div>
          <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto px-5 py-5">{body}</div>
          {footer ? (
            <div className="flex flex-col-reverse gap-2 border-t border-line px-5 py-3.5 sm:flex-row sm:justify-end">
              {footer}
            </div>
          ) : null}
        </DialogContent>
      </Dialog>
      <ConfirmDialog
        open={confirmClose}
        onOpenChange={setConfirmClose}
        title="Tutup panel tanpa menyimpan?"
        description="Perubahan yang belum disimpan akan hilang."
        tone={onSave ? 'primary' : 'danger'}
        cancelLabel="Lanjut mengisi"
        confirmLabel={onSave ? saveLabel : 'Buang perubahan'}
        onConfirm={async () => {
          if (onSave) await onSave()
          onOpenChange(false)
        }}
        {...(onSave
          ? {
              secondaryAction: {
                label: 'Buang perubahan',
                onAction: () => {
                  onOpenChange(false)
                },
              },
            }
          : {})}
      />
    </>
  )
}
