/**
 * Field khusus K03 di atas helper `components/form`: rupiah dengan pemisah ribuan, checkbox,
 * pemilih atasan dengan pencarian, dan kelompok field (`fieldset`).
 */
import { useQuery } from '@tanstack/react-query'
import { LoaderCircle, Search, X } from 'lucide-react'
import {
  type ChangeEvent,
  type ReactNode,
  useContext,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from 'react'
import { type FieldPath, useController, useFormContext, useWatch } from 'react-hook-form'

import { FieldFrame } from '@/components/form/form'
import { FormMetaContext, useFormFieldIds } from '@/components/form/form-context'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { describeError } from '@/lib/errors'
import { cn } from '@/lib/utils'

import { employeeFormClient } from './employee-form-api'
import { type EmployeeFormValues, formatRupiahDigits } from './employee-form-values'

type Name = FieldPath<EmployeeFormValues>

/** Kelompok field dengan judul (`fieldset` + `legend`); dua kolom mulai 640 px. */
export function FieldGroup({
  title,
  description,
  children,
  className,
}: {
  readonly title: string
  readonly description?: ReactNode
  readonly children: ReactNode
  readonly className?: string
}) {
  return (
    <fieldset className={cn('flex min-w-0 flex-col gap-4', className)}>
      <legend className="mb-1 text-body font-semibold text-ink">{title}</legend>
      {description ? <p className="-mt-2 text-table text-ink-muted">{description}</p> : null}
      <div className="grid min-w-0 gap-4 sm:grid-cols-2">{children}</div>
    </fieldset>
  )
}

/** Daftarkan label field kontrol buatan sendiri agar ringkasan error memakai label yang sama. */
function useRegisterLabel(name: string, label: string) {
  const meta = useContext(FormMetaContext)
  useEffect(() => {
    meta?.labels.set(name, label)
  }, [meta, name, label])
}

function describedBy(ids: ReturnType<typeof useFormFieldIds>, hint: boolean, warning: boolean) {
  const value = [hint ? ids.hintId : '', warning ? ids.warningId : '', ids.error ? ids.errorId : '']
    .filter(Boolean)
    .join(' ')
  return value === '' ? undefined : value
}

/**
 * Isian rupiah penuh: titik ribuan muncul saat mengetik ("12.500.000"), kursor tetap di digit
 * yang sama. Nilai form tetap string; diubah ke bilangan bulat saat disimpan (tanpa float).
 */
export function RupiahField({
  name,
  label,
  hint,
  required,
  warning,
}: {
  readonly name: Name
  readonly label: string
  readonly hint?: ReactNode
  readonly required?: boolean
  readonly warning?: ReactNode
}) {
  const { field } = useController<EmployeeFormValues>({ name })
  const ids = useFormFieldIds<EmployeeFormValues>(name)
  useRegisterLabel(name, label)
  const inputRef = useRef<HTMLInputElement | null>(null)
  const caret = useRef<number | null>(null)
  const value = typeof field.value === 'string' ? field.value : ''

  useLayoutEffect(() => {
    const input = inputRef.current
    const digitsBefore = caret.current
    if (!input || digitsBefore === null || document.activeElement !== input) return
    caret.current = null
    let position = 0
    let seen = 0
    while (position < value.length && seen < digitsBefore) {
      if (/\d/.test(value.charAt(position))) seen += 1
      position += 1
    }
    input.setSelectionRange(position, position)
  }, [value])

  const onChange = (event: ChangeEvent<HTMLInputElement>) => {
    const raw = event.target.value
    const cursor = event.target.selectionStart ?? raw.length
    caret.current = raw.slice(0, cursor).replace(/\D/g, '').length
    const formatted = formatRupiahDigits(raw)
    // Nol di depan yang dibuang menggeser hitungan digit.
    const dropped = raw.replace(/\D/g, '').length - formatted.replace(/\D/g, '').length
    caret.current = Math.max(0, caret.current - dropped)
    field.onChange(formatted)
  }

  return (
    <FieldFrame label={label} hint={hint} required={required ?? false} warning={warning} ids={ids}>
      <div className="relative">
        <span
          aria-hidden="true"
          className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-sm text-ink-muted"
        >
          Rp
        </span>
        <Input
          id={ids.id}
          name={field.name}
          ref={(element) => {
            inputRef.current = element
            field.ref(element)
          }}
          value={value}
          onChange={onChange}
          onBlur={field.onBlur}
          inputMode="numeric"
          autoComplete="off"
          aria-invalid={ids.error ? true : undefined}
          aria-required={required ? true : undefined}
          aria-describedby={describedBy(ids, Boolean(hint), Boolean(warning))}
          className={cn('pl-10 tabular-nums', warning && 'border-2 border-status-kuning-line')}
        />
      </div>
    </FieldFrame>
  )
}

/** Checkbox dengan label di kanan dan keterangan di bawah. */
export function CheckboxField({
  name,
  label,
  hint,
  className,
}: {
  readonly name: Name
  readonly label: string
  readonly hint?: ReactNode
  readonly className?: string
}) {
  const {
    field: { ref, value, onChange, onBlur },
  } = useController<EmployeeFormValues>({ name })
  const ids = useFormFieldIds<EmployeeFormValues>(name)
  useRegisterLabel(name, label)
  return (
    <div className={cn('flex flex-col gap-1', className)} data-slot="form-field">
      <div className="flex items-start gap-2.5">
        <Checkbox
          id={ids.id}
          ref={ref}
          checked={value === true}
          onCheckedChange={(checked) => {
            onChange(checked === true)
          }}
          onBlur={onBlur}
          aria-describedby={describedBy(ids, Boolean(hint), false)}
          aria-invalid={ids.error ? true : undefined}
          className="mt-0.5"
        />
        <Label htmlFor={ids.id} className="font-normal">
          {label}
        </Label>
      </div>
      {hint ? (
        <p id={ids.hintId} className="pl-6.5 text-caption text-ink-muted">
          {hint}
        </p>
      ) : null}
      {ids.error ? (
        <p id={ids.errorId} className="pl-6.5 text-caption font-medium text-status-merah-fg">
          {ids.error}
        </p>
      ) : null}
    </div>
  )
}

const MIN_QUERY = 2
const SEARCH_DELAY_MS = 300

/**
 * Atasan langsung: cari karyawan aktif (nama atau nomor), pilih dari hasil. Hasil berupa daftar
 * tombol biasa (bukan combobox ARIA), jadi keyboard dan pembaca layar tidak butuh pola khusus.
 */
export function ManagerField({ excludeId }: { readonly excludeId?: string | undefined }) {
  const name = 'job.manager_employee_id' as const
  const label = 'Atasan langsung'
  const { control, setValue } = useFormContext<EmployeeFormValues>()
  const managerId = useWatch({ control, name })
  const managerLabel = useWatch({ control, name: 'job.manager_label' })
  const ids = useFormFieldIds<EmployeeFormValues>(name)
  useRegisterLabel(name, label)
  const [text, setText] = useState('')
  const [query, setQuery] = useState('')
  const resultsId = useId()
  const searchRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    const timer = setTimeout(() => {
      setQuery(text.trim().slice(0, 100))
    }, SEARCH_DELAY_MS)
    return () => {
      clearTimeout(timer)
    }
  }, [text])

  const search = useQuery({
    queryKey: ['employees', 'manager-search', query],
    queryFn: ({ signal }) => employeeFormClient.searchManagers(query, signal),
    enabled: managerId === '' && query.length >= MIN_QUERY,
    throwOnError: false,
  })

  const choose = (id: string, display: string) => {
    setValue(name, id, { shouldDirty: true, shouldValidate: true })
    setValue('job.manager_label', display, { shouldDirty: true })
    setText('')
    setQuery('')
  }

  if (managerId !== '') {
    return (
      <FieldFrame label={label} ids={ids} hint="Atasan menyetujui cuti dan lembur karyawan ini.">
        <div
          id={ids.id}
          tabIndex={-1}
          className="flex min-h-10 flex-wrap items-center justify-between gap-2 rounded-md border border-input bg-surface-page px-3 py-1.5 text-sm text-ink"
        >
          <span className="min-w-0 break-words">{managerLabel || 'Atasan terpilih'}</span>
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={() => {
              setValue(name, '', { shouldDirty: true })
              setValue('job.manager_label', '', { shouldDirty: true })
              requestAnimationFrame(() => searchRef.current?.focus())
            }}
          >
            <X aria-hidden="true" />
            Ganti atasan
          </Button>
        </div>
      </FieldFrame>
    )
  }

  const items = (search.data ?? []).filter((item) => item.id !== excludeId)
  const searching = query.length >= MIN_QUERY

  return (
    <FieldFrame
      label={label}
      ids={ids}
      hint="Ketik minimal 2 huruf nama atau nomor karyawan, lalu pilih. Kosongkan bila tanpa atasan."
    >
      <div className="relative">
        <Search
          aria-hidden="true"
          className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-ink-muted"
        />
        <Input
          id={ids.id}
          ref={searchRef}
          type="search"
          value={text}
          autoComplete="off"
          onChange={(event) => {
            setText(event.target.value)
          }}
          aria-invalid={ids.error ? true : undefined}
          aria-describedby={[ids.hintId, ids.error ? ids.errorId : '', resultsId]
            .filter(Boolean)
            .join(' ')}
          className="pl-9"
        />
      </div>
      <div id={resultsId} aria-live="polite" className="text-table">
        {!searching ? null : search.isPending ? (
          <p className="flex items-center gap-2 text-ink-muted">
            <LoaderCircle aria-hidden="true" className="size-4 motion-safe:animate-spin" />
            Mencari karyawan
          </p>
        ) : search.error ? (
          <p className="flex flex-wrap items-center gap-2 text-status-merah-fg">
            {describeError(search.error).message}
            <Button type="button" size="sm" variant="outline" onClick={() => void search.refetch()}>
              Coba lagi
            </Button>
          </p>
        ) : items.length === 0 ? (
          <p className="text-ink-muted">Tidak ada karyawan aktif yang cocok.</p>
        ) : (
          <ul aria-label="Hasil pencarian atasan" className="flex flex-col gap-1">
            {items.map((item) => {
              const display = `${item.full_name} · ${item.employee_number}`
              return (
                <li key={item.id}>
                  <button
                    type="button"
                    onClick={() => {
                      choose(item.id, display)
                    }}
                    className="flex w-full min-w-0 cursor-pointer flex-col items-start rounded-md border border-line px-3 py-2 text-left hover:bg-surface-page"
                  >
                    <span className="font-semibold break-words text-ink">{display}</span>
                    {item.position ? (
                      <span className="break-words text-ink-muted">{item.position.name}</span>
                    ) : null}
                  </button>
                </li>
              )
            })}
          </ul>
        )}
      </div>
    </FieldFrame>
  )
}
