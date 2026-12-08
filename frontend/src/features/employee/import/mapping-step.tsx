/**
 * K04 langkah 2: petakan kolom file ke data karyawan. Pemetaan awal ditebak server dari judul
 * kolom. Kolom wajib yang belum dipetakan atau kolom file yang dipilih dua kali menahan "Lanjut"
 * dengan ringkasan error yang menuju pilihan kolomnya.
 */
import { CircleAlert, LoaderCircle } from 'lucide-react'
import { useId, useRef, useState } from 'react'

import { Banner } from '@/components/banner'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import type { EmployeeImport, ImportField, ImportTemplateColumn } from './import-api'
import {
  columnName,
  columnSample,
  type FieldMapping,
  ignoredColumns,
  type LocalPreview,
  type MappingErrors,
  validateMapping,
} from './import-mapping'

const formatter = new Intl.NumberFormat('id-ID')

export function MappingStep({
  data,
  template,
  preview,
  includeSalary,
  mapping,
  serverErrors,
  onChange,
  onReplaceFile,
  onSubmit,
  submitting,
  submitError,
}: {
  readonly data: EmployeeImport
  readonly template: readonly ImportTemplateColumn[]
  readonly preview: LocalPreview | null
  readonly includeSalary: boolean
  readonly mapping: FieldMapping
  /** Penolakan 422 dari server untuk pemetaan terakhir yang dikirim. */
  readonly serverErrors: MappingErrors
  readonly onChange: (mapping: FieldMapping) => void
  readonly onReplaceFile: () => void
  readonly onSubmit: () => void
  readonly submitting: boolean
  readonly submitError: string | null
}) {
  const idPrefix = useId()
  const summaryRef = useRef<HTMLDivElement>(null)
  const [localErrors, setLocalErrors] = useState<MappingErrors | null>(null)
  const errors: MappingErrors = { ...serverErrors, ...localErrors }
  const ignored = ignoredColumns(data.columns, mapping)
  const ignoredSalary =
    !includeSalary && ignored.some((column) => /gaji|salary/i.test(column.header))
  const selectId = (field: ImportField) => `${idPrefix}-${field}`

  const update = (field: ImportField, index: number | null) => {
    const next: Partial<Record<ImportField, number>> = { ...mapping }
    if (index === null) Reflect.deleteProperty(next, field)
    else next[field] = index
    onChange(next)
    // Setelah percobaan pertama, error diperbarui langsung saat pilihan berubah.
    if (localErrors) setLocalErrors(validateMapping(next, template, data.columns))
  }

  const submit = () => {
    if (submitting) return
    const found = validateMapping(mapping, template, data.columns)
    setLocalErrors(found)
    if (Object.keys(found).length > 0) {
      requestAnimationFrame(() => summaryRef.current?.focus())
      return
    }
    onSubmit()
  }

  const errorEntries = template.flatMap((column) => {
    const message = errors[column.field]
    return message ? [{ column, message }] : []
  })

  return (
    <form
      noValidate
      className="flex flex-col gap-4"
      onSubmit={(event) => {
        event.preventDefault()
        submit()
      }}
    >
      {errorEntries.length > 0 ? (
        <div
          ref={summaryRef}
          tabIndex={-1}
          role="alert"
          className="flex items-start gap-2.5 rounded-md border border-status-merah-fg bg-status-merah-bg px-4 py-3 text-table text-status-merah-fg outline-none focus-visible:outline-2"
        >
          <CircleAlert aria-hidden="true" className="mt-px size-4 shrink-0" />
          <div className="flex min-w-0 flex-col gap-1">
            <p className="font-semibold">
              Periksa {errorEntries.length} pemetaan kolom sebelum lanjut:
            </p>
            <ul className="list-disc pl-4">
              {errorEntries.map(({ column, message }) => (
                <li key={column.field}>
                  <a
                    href={`#${selectId(column.field)}`}
                    className="underline underline-offset-2"
                    onClick={(event) => {
                      const target = document.getElementById(selectId(column.field))
                      if (target) {
                        event.preventDefault()
                        target.focus()
                      }
                    }}
                  >
                    {message}
                  </a>
                </li>
              ))}
            </ul>
          </div>
        </div>
      ) : null}
      {submitError ? (
        <Banner tone="error" title="Pemetaan belum tersimpan">
          {submitError}
        </Banner>
      ) : null}

      <div className="rounded-lg border border-line bg-surface shadow-card">
        <div className="flex flex-col gap-1 border-b border-line px-4 py-3">
          <p className="text-table text-ink">
            <span className="font-semibold">{data.file_name}</span> ·{' '}
            {formatter.format(data.counts.total)} baris data · {data.columns.length} kolom
          </p>
          <p className="text-caption text-ink-muted">
            Kolom dicocokkan otomatis menurut judulnya. Periksa pilihan di bawah dan ubah bila
            perlu.
          </p>
        </div>
        <ul className="flex flex-col divide-y divide-line">
          {template.map((column) => {
            const index = mapping[column.field]
            const sample =
              index === undefined ? null : columnSample(index, column.field, preview, data)
            const message = errors[column.field]
            const hintId = `${selectId(column.field)}-hint`
            const errorId = `${selectId(column.field)}-error`
            return (
              <li
                key={column.field}
                className="grid gap-1.5 px-4 py-3 sm:grid-cols-[minmax(0,14rem)_minmax(0,1fr)] sm:items-start sm:gap-4"
              >
                <label htmlFor={selectId(column.field)} className="flex flex-col gap-0.5 sm:pt-2.5">
                  <span className="text-table font-semibold text-ink">
                    {column.header}
                    {column.required ? (
                      <>
                        <span aria-hidden="true" className="text-status-merah-fg">
                          {' '}
                          *
                        </span>
                        <span className="sr-only"> (wajib)</span>
                      </>
                    ) : null}
                  </span>
                  <span className="text-caption text-ink-muted">{column.format}</span>
                </label>
                <div className="flex min-w-0 flex-col gap-1">
                  <select
                    id={selectId(column.field)}
                    value={index === undefined ? '' : String(index)}
                    aria-invalid={message ? true : undefined}
                    aria-describedby={[message ? errorId : null, hintId].filter(Boolean).join(' ')}
                    onChange={(event) => {
                      update(
                        column.field,
                        event.target.value === '' ? null : Number(event.target.value),
                      )
                    }}
                    className={cn(
                      'h-10 w-full min-w-0 cursor-pointer rounded-md border border-input bg-surface px-3 text-sm outline-none sm:max-w-80',
                      index === undefined ? 'text-ink-muted' : 'text-ink',
                      'aria-invalid:border-2 aria-invalid:border-status-merah-fg',
                    )}
                  >
                    <option value="">Tidak dipakai</option>
                    {data.columns.map((fileColumn) => (
                      <option key={fileColumn.index} value={String(fileColumn.index)}>
                        {columnName(data.columns, fileColumn.index)}
                      </option>
                    ))}
                  </select>
                  {message ? (
                    <p id={errorId} className="text-caption font-medium text-status-merah-fg">
                      {message}
                    </p>
                  ) : null}
                  <p id={hintId} className="truncate text-caption text-ink-muted">
                    {index === undefined
                      ? column.required
                        ? 'Belum dipetakan.'
                        : 'Tidak diimpor.'
                      : sample === null
                        ? 'Belum ada contoh nilai.'
                        : `Contoh: ${sample}`}
                  </p>
                </div>
              </li>
            )
          })}
        </ul>
      </div>

      {ignored.length > 0 ? (
        <Banner tone="info" title={`${String(ignored.length)} kolom file tidak diimpor`}>
          {ignored.map((column) => columnName(data.columns, column.index)).join(', ')}.
          {ignoredSalary
            ? ' Gaji tidak ikut diimpor; gaji diisi oleh Payroll Admin di detail karyawan.'
            : null}
        </Banner>
      ) : null}

      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-between">
        <Button variant="outline" onClick={onReplaceFile}>
          Ganti file
        </Button>
        <Button type="submit" aria-busy={submitting || undefined}>
          {submitting ? (
            <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
          ) : null}
          Lanjut periksa data
        </Button>
      </div>
    </form>
  )
}
