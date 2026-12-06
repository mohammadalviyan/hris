import { CircleAlert, LoaderCircle } from 'lucide-react'
import { AlertDialog } from 'radix-ui'
import { type ReactNode, useId, useState } from 'react'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { describeError } from '@/lib/errors'
import { cn } from '@/lib/utils'

/**
 * Dialog konfirmasi aksi berisiko. Judul = aksi ("Kunci payroll Desember 2026?"), isi = dampak
 * ("240 slip akan final..."), tombol = kata kerja ("Kunci payroll"), bukan Ya/Tidak.
 *
 * `onConfirm` boleh async: selama berjalan tombol menampilkan loading (tetap aktif, klik ganda
 * diabaikan); bila gagal, pesan error tampil di dialog dan dialog tetap terbuka. `requireText`
 * meminta pengguna mengetik teks tertentu (mis. periode payroll) sebelum aksi dijalankan.
 */
export function ConfirmDialog({
  open,
  onOpenChange,
  trigger,
  title,
  description,
  confirmLabel,
  cancelLabel = 'Batal',
  tone = 'danger',
  onConfirm,
  requireText,
  secondaryAction,
}: {
  readonly open?: boolean
  readonly onOpenChange?: (open: boolean) => void
  /** Pemicu untuk pemakaian tanpa state sendiri; fokus kembali ke sini saat dialog ditutup. */
  readonly trigger?: ReactNode
  readonly title: string
  readonly description: ReactNode
  readonly confirmLabel: string
  readonly cancelLabel?: string
  readonly tone?: 'danger' | 'primary'
  readonly onConfirm: () => void | Promise<void>
  readonly requireText?: { readonly value: string; readonly label: string }
  /** Pilihan ketiga yang menutup dialog, mis. "Buang perubahan" di samping "Simpan perubahan". */
  readonly secondaryAction?: { readonly label: string; readonly onAction: () => void }
}) {
  const [internalOpen, setInternalOpen] = useState(false)
  const isOpen = open ?? internalOpen
  const [pending, setPending] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [typed, setTyped] = useState('')
  const [typedError, setTypedError] = useState<string | null>(null)
  const inputId = useId()
  const errorId = useId()

  const setOpen = (next: boolean) => {
    if (!next && pending) return
    if (!next) {
      setError(null)
      setTyped('')
      setTypedError(null)
    }
    setInternalOpen(next)
    onOpenChange?.(next)
  }

  const confirm = async () => {
    if (pending) return
    if (requireText && typed.trim() !== requireText.value) {
      setTypedError(`Ketik ${requireText.value} persis untuk melanjutkan.`)
      return
    }
    setPending(true)
    setError(null)
    try {
      await onConfirm()
      setPending(false)
      setOpen(false)
    } catch (caught) {
      setPending(false)
      setError(describeError(caught).message)
    }
  }

  return (
    <AlertDialog.Root open={isOpen} onOpenChange={setOpen}>
      {trigger ? <AlertDialog.Trigger asChild>{trigger}</AlertDialog.Trigger> : null}
      <AlertDialog.Portal>
        <AlertDialog.Overlay className="fixed inset-0 z-50 bg-overlay data-[state=open]:animate-in data-[state=open]:fade-in-0" />
        <AlertDialog.Content
          data-slot="confirm-dialog"
          className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[calc(100vw-2rem)] max-w-dialog -translate-x-1/2 -translate-y-1/2 flex-col overflow-y-auto rounded-lg bg-surface shadow-dialog outline-none data-[state=open]:animate-in data-[state=open]:fade-in-0"
        >
          <div className="flex flex-col gap-2 px-5 pt-5">
            <AlertDialog.Title className="text-title-2 text-ink">{title}</AlertDialog.Title>
            <AlertDialog.Description asChild>
              <div className="text-body text-ink-muted">{description}</div>
            </AlertDialog.Description>
          </div>
          <form
            noValidate
            className="flex flex-col"
            onSubmit={(event) => {
              event.preventDefault()
              void confirm()
            }}
          >
            <div className="flex flex-col gap-3 px-5 py-4">
              {requireText ? (
                <div className="flex flex-col gap-1.5">
                  <Label htmlFor={inputId}>{requireText.label}</Label>
                  <Input
                    id={inputId}
                    value={typed}
                    autoComplete="off"
                    aria-invalid={typedError ? true : undefined}
                    aria-describedby={typedError ? errorId : undefined}
                    onChange={(event) => {
                      setTyped(event.target.value)
                      setTypedError(null)
                    }}
                  />
                  {typedError ? (
                    <p id={errorId} className="text-caption font-medium text-status-merah-fg">
                      {typedError}
                    </p>
                  ) : null}
                </div>
              ) : null}
              {error ? (
                <p
                  role="alert"
                  className="flex items-start gap-2 rounded-md bg-status-merah-bg px-3 py-2 text-table text-status-merah-fg"
                >
                  <CircleAlert aria-hidden="true" className="mt-px size-4 shrink-0" />
                  {error}
                </p>
              ) : null}
            </div>
            <div className="flex flex-col-reverse gap-2 border-t border-line px-5 py-3.5 sm:flex-row sm:justify-end">
              <AlertDialog.Cancel asChild>
                <Button variant="outline">{cancelLabel}</Button>
              </AlertDialog.Cancel>
              {secondaryAction ? (
                <Button
                  variant="outline"
                  onClick={() => {
                    if (pending) return
                    setOpen(false)
                    secondaryAction.onAction()
                  }}
                >
                  {secondaryAction.label}
                </Button>
              ) : null}
              <Button
                type="submit"
                variant={tone === 'danger' ? 'destructive' : 'default'}
                aria-busy={pending || undefined}
                className={cn(pending && 'cursor-progress')}
              >
                {pending ? (
                  <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
                ) : null}
                {confirmLabel}
              </Button>
            </div>
          </form>
        </AlertDialog.Content>
      </AlertDialog.Portal>
    </AlertDialog.Root>
  )
}
