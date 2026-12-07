import { type ReactNode, useId } from 'react'
import type { FieldValues, UseFormReturn } from 'react-hook-form'

import { Form } from '@/components/form/form'
import { SidePanel, SidePanelClose } from '@/components/side-panel'
import { Button } from '@/components/ui/button'

/**
 * Form K02 di panel samping. `onSave` menyimpan dan menampilkan hasilnya; bila melempar, error
 * tampil di form (422 per field, lainnya di ringkasan atas) dan isian tetap.
 */
export function FormPanel<TValues extends FieldValues, TOutput extends FieldValues>({
  open,
  onClose,
  title,
  description,
  submitLabel,
  form,
  onSave,
  children,
}: {
  readonly open: boolean
  readonly onClose: () => void
  readonly title: string
  readonly description?: ReactNode
  readonly submitLabel: string
  readonly form: UseFormReturn<TValues, unknown, TOutput>
  readonly onSave: (values: TOutput) => Promise<void>
  readonly children: ReactNode
}) {
  const formId = useId()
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
      <Form id={formId} form={form} aria-label={title} onSubmit={onSave}>
        {children}
      </Form>
    </SidePanel>
  )
}
