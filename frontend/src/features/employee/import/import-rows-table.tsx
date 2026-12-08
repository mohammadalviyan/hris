/**
 * Tabel baris impor (langkah Periksa dan Selesai): filter status, nomor baris file, status, dan
 * nilai tiap kolom yang dipetakan. Sel bermasalah diberi latar merah, ikon, dan pesannya di
 * sel itu; error yang bukan milik kolom yang tampil ditulis di bawah status baris.
 *
 * Wadah gulir wajib `relative`: teks `sr-only` di sel (position: absolute) harus memakai wadah
 * itu sebagai blok acuan, kalau tidak ia lolos dari potongan `overflow-x-auto` dan melebarkan
 * halaman di 375 px.
 *
 * Tabel biasa, bukan `DataTable`: kolomnya mengikuti pemetaan file, semua baris sudah dimuat
 * (paling banyak 2.000), dan paginasinya di klien.
 */
import { Link } from '@tanstack/react-router'
import { ChevronLeft, ChevronRight, CircleAlert } from 'lucide-react'
import { useId, useState } from 'react'

import type { FieldError } from '@/api/client'
import { EmptyState } from '@/components/empty-state'
import { StatusBadge, type StatusTone } from '@/components/status-badge'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import type { EmployeeImport, ImportRow, ImportTemplateColumn } from './import-api'
import { cellErrorMessage } from './import-messages'
import { mappedFields, ROW_STATUS_LABEL } from './import-report'

export const PAGE_SIZE = 50
const formatter = new Intl.NumberFormat('id-ID')

const STATUS_TONE: Readonly<Record<ImportRow['status'], StatusTone>> = {
  pending: 'abu',
  valid: 'hijau',
  invalid: 'merah',
  created: 'biru',
  failed: 'merah',
}

export interface RowFilter {
  readonly id: string
  readonly label: string
  readonly match: (row: ImportRow) => boolean
  /** Judul state kosong bila filter tidak punya baris. */
  readonly emptyTitle: string
}

export function ImportRowsTable({
  data,
  template,
  filters,
  initialFilter,
  label,
}: {
  readonly data: EmployeeImport
  readonly template: readonly ImportTemplateColumn[]
  readonly filters: readonly [RowFilter, ...RowFilter[]]
  readonly initialFilter?: string
  /** Nama tabel untuk pembaca layar. */
  readonly label: string
}) {
  const [filterId, setFilterId] = useState(initialFilter ?? filters[0].id)
  const [page, setPage] = useState(0)
  const groupId = useId()
  const filter = filters.find((item) => item.id === filterId) ?? filters[0]
  const rows = data.rows.filter(filter.match)
  const fields = mappedFields(data, template)
  const shownFields = new Set<string>(fields.map((field) => field.field))
  const nameField = fields.find((field) => field.field === 'full_name')
  const pageCount = Math.max(1, Math.ceil(rows.length / PAGE_SIZE))
  const currentPage = Math.min(page, pageCount - 1)
  const start = currentPage * PAGE_SIZE
  const pageRows = rows.slice(start, start + PAGE_SIZE)

  return (
    <div className="flex flex-col gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div role="group" aria-labelledby={groupId} className="flex flex-wrap items-center gap-2">
          <span id={groupId} className="text-table font-semibold text-ink">
            Tampilkan
          </span>
          {filters.map((item) => {
            const count = data.rows.filter(item.match).length
            const active = item.id === filter.id
            return (
              <Button
                key={item.id}
                size="sm"
                variant={active ? 'default' : 'outline'}
                aria-pressed={active}
                onClick={() => {
                  setFilterId(item.id)
                  setPage(0)
                }}
              >
                {item.label} ({formatter.format(count)})
              </Button>
            )
          })}
        </div>
        <p aria-live="polite" className="text-table text-ink-muted">
          {rows.length === 0
            ? 'Tidak ada baris'
            : `Baris ${formatter.format(start + 1)}–${formatter.format(start + pageRows.length)} dari ${formatter.format(rows.length)}`}
        </p>
      </div>

      {rows.length === 0 ? (
        <div className="rounded-lg border border-line bg-surface shadow-card">
          <EmptyState
            headingLevel={3}
            title={filter.emptyTitle}
            action={
              filter.id === filters[0].id ? undefined : (
                <Button
                  variant="outline"
                  onClick={() => {
                    setFilterId(filters[0].id)
                    setPage(0)
                  }}
                >
                  Tampilkan {filters[0].label.toLowerCase()} baris
                </Button>
              )
            }
          />
        </div>
      ) : (
        <div
          role="region"
          aria-label={label}
          tabIndex={0}
          className="relative overflow-x-auto rounded-lg border border-line bg-surface shadow-card"
        >
          <table className="w-full border-collapse text-left text-table">
            <caption className="sr-only">
              {label}, {filter.label.toLowerCase()}
            </caption>
            <thead className="bg-surface-page text-ink-muted">
              <tr>
                <th scope="col" className="px-3 py-2 font-semibold whitespace-nowrap">
                  Baris
                </th>
                <th scope="col" className="px-3 py-2 font-semibold">
                  Status
                </th>
                {fields.map((field) => (
                  <th
                    key={field.field}
                    scope="col"
                    className="px-3 py-2 font-semibold whitespace-nowrap"
                  >
                    {field.header}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {pageRows.map((row) => {
                const rowErrors = row.errors.filter((error) => !shownFields.has(error.field))
                return (
                  <tr key={row.line} className="border-t border-line align-top">
                    <th scope="row" className="px-3 py-2 font-semibold text-ink tabular-nums">
                      {row.line}
                    </th>
                    <td className="min-w-40 px-3 py-2">
                      <div className="flex flex-col items-start gap-1">
                        <StatusBadge tone={STATUS_TONE[row.status]}>
                          {ROW_STATUS_LABEL[row.status]}
                        </StatusBadge>
                        {rowErrors.map((error) => (
                          <CellError
                            key={`${error.field}-${error.code}`}
                            error={error}
                            column={template.find((column) => column.field === error.field)}
                            withLabel
                          />
                        ))}
                      </div>
                    </td>
                    {fields.map((field) => {
                      const value = row.values[field.field] ?? null
                      const errors = row.errors.filter((error) => error.field === field.field)
                      const link =
                        field === nameField && row.employee_id !== null && value !== null ? (
                          <Link
                            to="/karyawan/$employeeId"
                            params={{ employeeId: row.employee_id }}
                            className="font-semibold text-brand-600 underline-offset-2 hover:underline"
                          >
                            {value}
                          </Link>
                        ) : null
                      return (
                        <td
                          key={field.field}
                          className={cn(
                            'max-w-64 min-w-32 px-3 py-2',
                            errors.length > 0 &&
                              'bg-status-merah-bg shadow-[inset_3px_0_0_var(--color-status-merah-fg)]',
                          )}
                        >
                          {link ??
                            (value === null ? (
                              <span className="text-ink-muted">Kosong</span>
                            ) : (
                              <span className="break-words text-ink">{value}</span>
                            ))}
                          {errors.map((error) => (
                            <CellError
                              key={error.code}
                              error={error}
                              column={field}
                              withLabel={false}
                            />
                          ))}
                        </td>
                      )
                    })}
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}

      {pageCount > 1 ? (
        <nav aria-label="Halaman baris" className="flex items-center justify-end gap-2">
          <Button
            size="sm"
            variant="outline"
            disabled={currentPage === 0}
            onClick={() => {
              setPage(currentPage - 1)
            }}
          >
            <ChevronLeft aria-hidden="true" />
            Sebelumnya
          </Button>
          <span className="text-table text-ink-muted">
            Halaman {currentPage + 1} dari {pageCount}
          </span>
          <Button
            size="sm"
            variant="outline"
            disabled={currentPage >= pageCount - 1}
            onClick={() => {
              setPage(currentPage + 1)
            }}
          >
            Berikutnya
            <ChevronRight aria-hidden="true" />
          </Button>
        </nav>
      ) : null}
    </div>
  )
}

function CellError({
  error,
  column,
  withLabel,
}: {
  readonly error: FieldError
  readonly column: ImportTemplateColumn | undefined
  readonly withLabel: boolean
}) {
  const message = cellErrorMessage(error, column)
  return (
    <p className="mt-1 flex items-start gap-1 text-caption font-medium text-status-merah-fg">
      <CircleAlert aria-hidden="true" className="mt-px size-3.5 shrink-0" />
      <span>
        <span className="sr-only">Error: </span>
        {withLabel && column ? `${column.header}: ` : null}
        {message}
      </span>
    </p>
  )
}
