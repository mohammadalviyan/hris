import { useQueryClient } from '@tanstack/react-query'
import type { ReactNode } from 'react'
import { useId } from 'react'
import type { FieldValues, UseFormReturn } from 'react-hook-form'

import { Form } from '@/components/form/form'
import { SidePanel, SidePanelClose } from '@/components/side-panel'
import { useToast } from '@/components/toast-context'
import { Button } from '@/components/ui/button'

/**
 * Form tambah/ubah Pengaturan di panel samping, pola yang sama dengan Organisasi: simpan memanggil
 * `onSave`, lalu `invalidate`, toast `savedMessage`, panel tertutup. Gagal → error di form (422
 * per field, lainnya di ringkasan atas), isian tetap, panel tetap terbuka.
 */
export function SettingsFormPanel<TValues extends FieldValues, TOutput extends FieldValues>({
  onClose,
  title,
  description,
  submitLabel,
  form,
  onSave,
  invalidate,
  savedMessage,
  children,
}: {
  readonly onClose: () => void
  readonly title: string
  readonly description?: ReactNode
  readonly submitLabel: string
  readonly form: UseFormReturn<TValues, unknown, TOutput>
  readonly onSave: (values: TOutput) => Promise<unknown>
  readonly invalidate: (queryClient: ReturnType<typeof useQueryClient>) => Promise<void>
  readonly savedMessage: (values: TOutput) => string
  readonly children: ReactNode
}) {
  const formId = useId()
  const queryClient = useQueryClient()
  const toast = useToast()
  const submitting = form.formState.isSubmitting

  return (
    <SidePanel
      open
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
          try {
            await onSave(values)
          } finally {
            // Simpan dua langkah bisa berhasil sebagian; daftar tetap mengikuti server.
            await invalidate(queryClient)
          }
          toast.show({ message: savedMessage(values), tone: 'success' })
          onClose()
        }}
      >
        {children}
      </Form>
    </SidePanel>
  )
}

/**
 * Baris atas satu tab Pengaturan: keterangan singkat di kiri, aksi di kanan. Tanpa judul karena
 * nama tab sudah menjadi judulnya.
 */
export function TabIntro({
  children,
  action,
}: {
  readonly children: ReactNode
  readonly action?: ReactNode
}) {
  return (
    <div className="flex flex-wrap items-start justify-between gap-3">
      <p className="max-w-prose min-w-0 text-body text-ink-muted">{children}</p>
      {action}
    </div>
  )
}
