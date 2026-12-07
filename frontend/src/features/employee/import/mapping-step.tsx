/**
 * K04 langkah 2: petakan kolom file ke kolom impor. Kolom dicocokkan otomatis menurut nama;
 * kolom wajib yang belum dipetakan atau kolom file yang dipakai dua kali menahan "Lanjut" dengan
 * ringkasan error yang menuju pilihan kolomnya.
 */
import { CircleAlert, LoaderCircle } from 'lucide-react'
import { useId, useRef, useState } from 'react'

import { Banner } from '@/components/banner'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import {
  type ColumnMapping,
  type ImportField,
  looksLikeSalary,
  type MappingErrors,
  maskSample,
  unmappedHeaders,
  validateMapping,
} from './import-fields'
import type { CsvFile } from './read-csv-file'

const formatter = new Intl.NumberFormat('id-ID')

function sampleFor(file: CsvFile, header: string | null): string | null {
  if (header === null) return null
  const index = file.headers.indexOf(header)
  if (index < 0) return null
  const row = file.rows.find((candidate) => (candidate[index] ?? '').trim() !== '')
  return row ? (row[index] ?? '') : null
}

export function MappingStep({
  file,
  fields,
  includeSalary,
  mapping,
  onChange,
  onBack,
  onSubmit,
  submitting = false,
  submitError,
}: {
  readonly file: CsvFile
  readonly fields: readonly ImportField[]
  readonly includeSalary: boolean
  readonly mapping: ColumnMapping
  readonly onChange: (mapping: ColumnMapping) => void
  readonly onBack: () => void
  readonly onSubmit: () => void
  readonly submitting?: boolean
  /** Penolakan server saat file dikirim; ditampilkan di atas daftar kolom. */
  readonly submitError?: string | null
}) {
  const idPrefix = useId()
  const summaryRef = useRef<HTMLDivElement>(null)
  const [errors, setErrors] = useState<MappingErrors | null>(null)
  const ignored = unmappedHeaders(file.headers, mapping)
  const ignoredSalary = includeSalary ? [] : ignored.filter(looksLikeSalary)
  const selectId = (key: string) => `${idPrefix}-${key}`

  const update = (key: string, header: string | null) => {
    const next = { ...mapping, [key]: header }
    onChange(next)
    // Setelah percobaan pertama, error diperbarui langsung saat pilihan berubah.
    if (errors) setErrors(validateMapping(next, fields))
  }

  const submit = () => {
    if (submitting) return
    const found = validateMapping(mapping, fields)
    setErrors(found)
    if (Object.keys(found).length > 0) {
      requestAnimationFrame(() => summaryRef.current?.focus())
      return
    }
    onSubmit()
  }

  const errorEntries = errors
    ? fields.flatMap((field) => {
        const message = errors[field.key]
        return message ? [{ field, message }] : []
      })
    : []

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
              {errorEntries.map(({ field, message }) => (
                <li key={field.key}>
                  <a
                    href={`#${selectId(field.key)}`}
                    className="underline underline-offset-2"
                    onClick={(event) => {
                      const target = document.getElementById(selectId(field.key))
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
        <Banner tone="error" title="File belum bisa diperiksa">
          {submitError}
        </Banner>
      ) : null}
      {file.legacyEncoding ? (
        <Banner tone="warning" title="File bukan UTF-8">
          Huruf non-Latin bisa terbaca salah. Bila nama di contoh tampak aneh, simpan ulang file
          dari Excel sebagai &quot;CSV UTF-8&quot;, lalu unggah lagi.
        </Banner>
      ) : null}

      <div className="rounded-lg border border-line bg-surface shadow-card">
        <div className="flex flex-col gap-1 border-b border-line px-4 py-3">
          <p className="text-table text-ink">
            <span className="font-semibold">{file.name}</span> ·{' '}
            {formatter.format(file.rows.length)} baris data · {file.headers.length} kolom
          </p>
          <p className="text-caption text-ink-muted">
            Kolom dicocokkan otomatis menurut nama. Periksa pilihan di bawah dan ubah bila perlu.
          </p>
        </div>
        <ul className="flex flex-col divide-y divide-line">
          {fields.map((field) => {
            const header = mapping[field.key] ?? null
            const sample = sampleFor(file, header)
            const message = errors?.[field.key]
            const hintId = `${selectId(field.key)}-hint`
            const errorId = `${selectId(field.key)}-error`
            return (
              <li
                key={field.key}
                className="grid gap-1.5 px-4 py-3 sm:grid-cols-[minmax(0,14rem)_minmax(0,1fr)] sm:items-start sm:gap-4"
              >
                <label htmlFor={selectId(field.key)} className="flex flex-col gap-0.5 sm:pt-2.5">
                  <span className="text-table font-semibold text-ink">
                    {field.label}
                    {field.required ? (
                      <>
                        <span aria-hidden="true" className="text-status-merah-fg">
                          {' '}
                          *
                        </span>
                        <span className="sr-only"> (wajib)</span>
                      </>
                    ) : null}
                  </span>
                  <span className="text-caption text-ink-muted">{field.format}</span>
                </label>
                <div className="flex min-w-0 flex-col gap-1">
                  <select
                    id={selectId(field.key)}
                    value={header ?? ''}
                    aria-invalid={message ? true : undefined}
                    aria-describedby={[message ? errorId : null, hintId].filter(Boolean).join(' ')}
                    onChange={(event) => {
                      update(field.key, event.target.value === '' ? null : event.target.value)
                    }}
                    className={cn(
                      'h-10 w-full min-w-0 cursor-pointer rounded-md border border-input bg-surface px-3 text-sm outline-none sm:max-w-80',
                      header === null ? 'text-ink-muted' : 'text-ink',
                      'aria-invalid:border-2 aria-invalid:border-status-merah-fg',
                    )}
                  >
                    <option value="">Tidak dipakai</option>
                    {file.headers
                      .filter((name) => name !== '')
                      .map((name) => (
                        <option key={name} value={name}>
                          {name}
                        </option>
                      ))}
                  </select>
                  {message ? (
                    <p id={errorId} className="text-caption font-medium text-status-merah-fg">
                      {message}
                    </p>
                  ) : null}
                  <p id={hintId} className="truncate text-caption text-ink-muted">
                    {header === null
                      ? field.required
                        ? 'Belum dipetakan.'
                        : 'Tidak diimpor.'
                      : sample === null
                        ? 'Kolom ini kosong di semua baris.'
                        : `Contoh: ${maskSample(sample, field.sensitive === true)}`}
                  </p>
                </div>
              </li>
            )
          })}
        </ul>
      </div>

      {ignored.length > 0 ? (
        <Banner tone="info" title={`${String(ignored.length)} kolom file tidak diimpor`}>
          {ignored.join(', ')}.
          {ignoredSalary.length > 0
            ? ' Gaji tidak ikut diimpor dan tidak dikirim ke server; gaji diisi oleh Payroll Admin di detail karyawan.'
            : null}
        </Banner>
      ) : null}

      <div className="flex flex-col-reverse gap-2 sm:flex-row sm:justify-between">
        <Button variant="outline" onClick={onBack}>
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
