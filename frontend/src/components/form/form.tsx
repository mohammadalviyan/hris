/**
 * Form helpers (docs/07-ui-screens.md#komponen-bersama, Form): label di atas, contoh format di
 * bawah field, error di bawah field + ringkasan di atas saat simpan, tombol simpan tidak pernah
 * dinonaktifkan. Dipakai bersama `useAppForm` (React Hook Form + Zod). Form dari `useForm`
 * langsung wajib memakai `shouldFocusError: false` agar fokus tidak direbut dari ringkasan.
 *
 * ```tsx
 * const form = useAppForm(schema, { email: '' })
 * <Form form={form} onSubmit={(values) => save.mutateAsync(values)}>
 *   <TextField name="email" label="Email kerja" hint="Contoh: nama@perusahaan.co.id" required />
 *   <FormSubmit>Simpan karyawan</FormSubmit>
 * </Form>
 * ```
 */
import { CircleAlert, LoaderCircle, TriangleAlert } from 'lucide-react'
import {
  type ComponentProps,
  type ReactNode,
  useContext,
  useEffect,
  useId,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import {
  type FieldPath,
  type FieldValues,
  FormProvider,
  type UseFormRegisterReturn,
  type UseFormReturn,
  useFormContext,
  useFormState,
} from 'react-hook-form'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { isForbiddenError } from '@/features/access/forbidden'
import { describeError } from '@/lib/errors'
import { cn } from '@/lib/utils'

import { fieldDomId, FormMetaContext, useFormFieldIds } from './form-context'
import { applyServerErrors, collectErrors } from './form-utils'

const SERVER_ERROR = 'root.server' as const

export function Form<TValues extends FieldValues, TOutput extends FieldValues>({
  form,
  onSubmit,
  children,
  className,
  id,
  'aria-label': ariaLabel,
}: {
  readonly form: UseFormReturn<TValues, unknown, TOutput>
  /**
   * Dipanggil dengan nilai yang lolos skema. Error yang dilempar ditangani di sini: 422 dengan
   * `errors[]` dipasang ke field, error lain tampil di ringkasan atas form. Isian tidak hilang.
   */
  readonly onSubmit: (values: TOutput) => unknown
  readonly children: ReactNode
  readonly className?: string
  /** Untuk tombol kirim di luar form (mis. footer SidePanel): `<Button type="submit" form={id}>`. */
  readonly id?: string
  readonly 'aria-label'?: string
}) {
  const idPrefix = useId()
  const meta = useMemo(() => ({ idPrefix, labels: new Map<string, string>() }), [idPrefix])
  const summaryRef = useRef<HTMLDivElement>(null)
  const [showSummary, setShowSummary] = useState(false)
  // Setiap simpan gagal menaikkan angka ini; fokus dipindah setelah React memasang ringkasan.
  // Jangan pakai requestAnimationFrame: frame bisa datang sebelum commit sehingga ref masih null
  // dan fokus hilang diam-diam.
  const [summaryFocusRequest, setSummaryFocusRequest] = useState(0)
  useLayoutEffect(() => {
    if (summaryFocusRequest > 0) summaryRef.current?.focus()
  }, [summaryFocusRequest])

  return (
    <FormProvider {...form}>
      <FormMetaContext value={meta}>
        <form
          id={id}
          noValidate
          aria-label={ariaLabel}
          onSubmit={(event) => {
            // Klik ganda saat masih menyimpan diabaikan; tombol tetap aktif.
            if (form.formState.isSubmitting) {
              event.preventDefault()
              return
            }
            const focusSummary = () => {
              setShowSummary(true)
              setSummaryFocusRequest((count) => count + 1)
            }
            const submit = form.handleSubmit(
              async (values) => {
                setShowSummary(false)
                form.clearErrors(SERVER_ERROR)
                try {
                  await onSubmit(values)
                } catch (error) {
                  if (!applyServerErrors(form, error)) {
                    form.setError(SERVER_ERROR, {
                      type: 'server',
                      message: isForbiddenError(error)
                        ? 'Anda tidak punya akses untuk menyimpan data ini.'
                        : describeError(error).message,
                    })
                  }
                  focusSummary()
                }
              },
              () => {
                focusSummary()
              },
            )
            void submit(event)
          }}
          className={cn('flex flex-col gap-4', className)}
        >
          {showSummary ? <FormErrorSummary ref={summaryRef} /> : null}
          {children}
        </form>
      </FormMetaContext>
    </FormProvider>
  )
}

/** Ringkasan error di atas form setelah simpan gagal; setiap butir menuju field-nya. */
function FormErrorSummary({ ref }: { readonly ref: React.Ref<HTMLDivElement> }) {
  const meta = useContext(FormMetaContext)
  const { control } = useFormContext()
  const { errors } = useFormState({ control })
  const fieldErrors = collectErrors(errors)
  const serverMessage = errors.root?.server?.message

  if (!meta || (fieldErrors.length === 0 && !serverMessage)) return null
  return (
    <div
      ref={ref}
      tabIndex={-1}
      role="alert"
      data-slot="form-error-summary"
      className="flex items-start gap-2.5 rounded-md border border-status-merah-fg bg-status-merah-bg px-4 py-3 text-table text-status-merah-fg outline-none focus-visible:outline-2"
    >
      <CircleAlert aria-hidden="true" className="mt-px size-4 shrink-0" />
      <div className="flex min-w-0 flex-col gap-1">
        {serverMessage ? <p className="font-semibold">{serverMessage}</p> : null}
        {fieldErrors.length > 0 ? (
          <>
            <p className="font-semibold">Periksa {fieldErrors.length} isian sebelum menyimpan:</p>
            <ul className="list-disc pl-4">
              {fieldErrors.map((item) => (
                <li key={item.name}>
                  <a
                    href={`#${fieldDomId(meta.idPrefix, item.name)}`}
                    className="underline underline-offset-2"
                    onClick={(event) => {
                      const target = document.getElementById(fieldDomId(meta.idPrefix, item.name))
                      if (target) {
                        event.preventDefault()
                        target.focus()
                      }
                    }}
                  >
                    {meta.labels.get(item.name) ? `${meta.labels.get(item.name) ?? ''}: ` : ''}
                    {item.message}
                  </a>
                </li>
              ))}
            </ul>
          </>
        ) : null}
      </div>
    </div>
  )
}

/** Props yang diteruskan `FormField` ke kontrolnya (input, textarea, select bawaan). */
export type FieldControlProps = UseFormRegisterReturn & {
  readonly id: string
  readonly 'aria-invalid': true | undefined
  readonly 'aria-describedby': string | undefined
  readonly 'aria-required': true | undefined
}

interface FieldFrameProps {
  readonly label: string
  /** Contoh format atau bantuan, tampil di bawah field. */
  readonly hint?: ReactNode
  readonly required?: boolean
  /** Peringatan kuning yang tidak menghalangi simpan (mis. gaji di bawah UMK). */
  readonly warning?: ReactNode
  readonly className?: string
}

/**
 * Bingkai satu field: label, kontrol, keterangan, peringatan, error. Kontrol dirender lewat
 * fungsi yang menerima `register(name)` beserta id dan atribut ARIA.
 */
export function FormField<TValues extends FieldValues>({
  name,
  children,
  ...frame
}: FieldFrameProps & {
  readonly name: FieldPath<TValues>
  readonly children: (control: FieldControlProps) => ReactNode
}) {
  const { register } = useFormContext<TValues>()
  const ids = useFormFieldIds<TValues>(name)
  const meta = useContext(FormMetaContext)
  useEffect(() => {
    meta?.labels.set(name, frame.label)
  }, [meta, name, frame.label])

  const control: FieldControlProps = {
    ...register(name),
    id: ids.id,
    'aria-invalid': ids.error ? true : undefined,
    'aria-describedby': describedBy(
      frame.hint ? ids.hintId : undefined,
      frame.warning ? ids.warningId : undefined,
      ids.error ? ids.errorId : undefined,
    ),
    'aria-required': frame.required ? true : undefined,
  }
  return (
    <FieldFrame {...frame} ids={ids}>
      {children(control)}
    </FieldFrame>
  )
}

/**
 * Bingkai field tanpa `register`, untuk kontrol yang dikendalikan sendiri (`useController`).
 * Pakai `useFormFieldIds(name)` untuk id yang sama.
 */
export function FieldFrame({
  label,
  hint,
  required,
  warning,
  className,
  ids,
  children,
}: FieldFrameProps & {
  readonly ids: ReturnType<typeof useFormFieldIds>
  readonly children: ReactNode
}) {
  return (
    <div className={cn('flex flex-col gap-1.5', className)} data-slot="form-field">
      <Label htmlFor={ids.id}>
        {label}
        {required ? <span className="ml-1 font-normal text-ink-muted">(wajib)</span> : null}
      </Label>
      {children}
      {hint ? (
        <p id={ids.hintId} className="text-caption text-ink-muted">
          {hint}
        </p>
      ) : null}
      {warning ? (
        <p
          id={ids.warningId}
          className="flex items-start gap-1 text-caption font-medium text-status-kuning-fg"
        >
          <TriangleAlert aria-hidden="true" className="mt-px size-3.5 shrink-0" />
          {warning}
        </p>
      ) : null}
      {ids.error ? (
        <p
          id={ids.errorId}
          className="flex items-start gap-1 text-caption font-medium text-status-merah-fg"
        >
          <CircleAlert aria-hidden="true" className="mt-px size-3.5 shrink-0" />
          {ids.error}
        </p>
      ) : null}
    </div>
  )
}

/** Field teks satu baris: `FormField` + `Input`. */
export function TextField<TValues extends FieldValues>({
  name,
  label,
  hint,
  required,
  warning,
  className,
  ...inputProps
}: FieldFrameProps & {
  readonly name: FieldPath<TValues>
} & Omit<ComponentProps<typeof Input>, 'name' | 'id' | 'required' | 'className'>) {
  return (
    <FormField<TValues>
      name={name}
      label={label}
      hint={hint}
      required={required ?? false}
      warning={warning}
      {...(className ? { className } : {})}
    >
      {(control) => (
        <Input
          {...inputProps}
          {...control}
          className={warning ? 'border-2 border-status-kuning-line' : undefined}
        />
      )}
    </FormField>
  )
}

/**
 * Tombol simpan form. Tidak pernah `disabled`: selama menyimpan tombol menampilkan loading dan
 * `aria-busy`; klik ganda diabaikan oleh `Form` selama penyimpanan berjalan.
 */
export function FormSubmit({
  children,
  pendingLabel,
  className,
  ...props
}: Omit<ComponentProps<typeof Button>, 'type'> & { readonly pendingLabel?: string }) {
  const { control } = useFormContext()
  const { isSubmitting } = useFormState({ control })
  return (
    <Button
      type="submit"
      aria-busy={isSubmitting || undefined}
      className={cn(isSubmitting && 'cursor-progress', className)}
      {...props}
    >
      {isSubmitting ? (
        <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
      ) : null}
      {isSubmitting && pendingLabel ? pendingLabel : children}
    </Button>
  )
}

function describedBy(...ids: (string | undefined)[]): string | undefined {
  const value = ids.filter(Boolean).join(' ')
  return value === '' ? undefined : value
}

const controlClass =
  'w-full min-w-0 rounded-md border border-input bg-surface px-3 text-sm text-ink outline-none aria-invalid:border-2 aria-invalid:border-status-merah-fg'

export interface SelectOption {
  readonly value: string
  readonly label: string
}

/**
 * Pilihan satu nilai dengan `<select>` bawaan browser (keyboard dan pembaca layar sudah benar,
 * juga di HP). `placeholder` menjadi pilihan kosong pertama, mis. "Pilih entitas".
 */
export function SelectField<TValues extends FieldValues>({
  name,
  options,
  placeholder,
  ...frame
}: FieldFrameProps & {
  readonly name: FieldPath<TValues>
  readonly options: readonly SelectOption[]
  readonly placeholder?: string
}) {
  return (
    <FormField<TValues> name={name} {...frame}>
      {(control) => (
        <select {...control} className={cn(controlClass, 'h-10 cursor-pointer')}>
          {placeholder === undefined ? null : <option value="">{placeholder}</option>}
          {options.map((option) => (
            <option key={option.value} value={option.value}>
              {option.label}
            </option>
          ))}
        </select>
      )}
    </FormField>
  )
}

/** Isian teks beberapa baris, mis. alamat. */
export function TextareaField<TValues extends FieldValues>({
  name,
  rows = 3,
  ...frame
}: FieldFrameProps & { readonly name: FieldPath<TValues>; readonly rows?: number }) {
  return (
    <FormField<TValues> name={name} {...frame}>
      {(control) => <textarea {...control} rows={rows} className={cn(controlClass, 'py-2')} />}
    </FormField>
  )
}
