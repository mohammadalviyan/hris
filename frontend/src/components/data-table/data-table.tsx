/**
 * Tabel data (docs/07-ui-screens.md#komponen-bersama, DataTable): toolbar cari + filter + aksi,
 * chip filter aktif, sort, pilih banyak + aksi massal, paginasi cursor, kerangka loading, state
 * kosong dan tidak ada hasil, error dengan Coba lagi.
 *
 * Data, filter, sort, dan halaman dimiliki halaman modul (biasanya di search param URL) dan
 * dikirim ke API; tabel hanya menampilkan. Sort klien (`manualSorting={false}`) hanya untuk daftar
 * kecil yang dimuat utuh.
 */
import {
  type OnChangeFn,
  type Row,
  type RowData,
  type RowSelectionState,
  type SortingState,
  useTable,
} from '@tanstack/react-table'
import { ArrowDown, ArrowUp, ArrowUpDown, ChevronLeft, ChevronRight, X } from 'lucide-react'
import { type ReactNode, useMemo } from 'react'

import { EmptyState } from '@/components/empty-state'
import { ErrorState } from '@/components/error-state'
import { LoadingRegion, Skeleton } from '@/components/skeleton'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { cn } from '@/lib/utils'

import { type DataTableColumn, dataTableFeatures } from './data-table-features'
import type { CursorPaginationProps } from './use-cursor-pagination'

export interface ActiveFilter {
  readonly id: string
  /** Teks chip, mis. "Cabang: Bandung". */
  readonly label: string
  readonly onRemove: () => void
}

export interface DataTableSelection<TData> {
  readonly rowSelection: RowSelectionState
  readonly onRowSelectionChange: OnChangeFn<RowSelectionState>
  /** Aksi massal untuk baris terpilih, mis. tombol "Setujui sekaligus". */
  readonly bulkActions: (selectedIds: readonly string[]) => ReactNode
  /** Nama baris untuk label checkbox ("Pilih Rizky Pratama"). */
  readonly rowLabel: (row: TData) => string
}

export interface DataTableProps<TData extends RowData> {
  /** Nama tabel untuk pembaca layar, mis. "Daftar karyawan". */
  readonly label: string
  /** Definisikan di luar komponen (stabil) dengan `dataTableColumns<T>()`. */
  readonly columns: readonly DataTableColumn<TData>[]
  /** `undefined` selama data pertama dimuat. */
  readonly data: readonly TData[] | undefined
  readonly getRowId: (row: TData) => string
  readonly loading?: boolean
  /** Sedang memuat ulang dengan data lama masih tampil (mis. pindah halaman). */
  readonly fetching?: boolean
  readonly error?: unknown
  readonly onRetry?: () => void
  readonly toolbar?: ReactNode
  readonly filters?: readonly ActiveFilter[]
  readonly onClearFilters?: () => void
  readonly sorting?: SortingState
  readonly onSortingChange?: OnChangeFn<SortingState>
  /** Bawaan `true`: data sudah diurutkan server sesuai `sorting`. */
  readonly manualSorting?: boolean
  readonly selection?: DataTableSelection<TData>
  readonly pagination?: CursorPaginationProps
  /** Tampil bila belum ada data sama sekali (tanpa filter), berisi aksi berikutnya. */
  readonly emptyState: ReactNode
  /** Tampil bila filter/pencarian tidak menghasilkan apa-apa. Bawaan: "Tidak ada data yang cocok". */
  readonly noResults?: ReactNode
  readonly skeletonRows?: number
  readonly className?: string
}

const EMPTY_SORTING: SortingState = []
const EMPTY_SELECTION: RowSelectionState = {}
const NO_ROWS: readonly never[] = []

export function DataTable<TData extends RowData>({
  label,
  columns,
  data,
  getRowId,
  loading = false,
  fetching = false,
  error,
  onRetry,
  toolbar,
  filters = NO_ROWS,
  onClearFilters,
  sorting = EMPTY_SORTING,
  onSortingChange,
  manualSorting = true,
  selection,
  pagination,
  emptyState,
  noResults,
  skeletonRows = 5,
  className,
}: DataTableProps<TData>) {
  const allColumns = useMemo(
    () => (selection ? [selectionColumn(selection.rowLabel), ...columns] : [...columns]),
    [columns, selection],
  )
  const rows = (data ?? NO_ROWS) as TData[]
  const table = useTable({
    features: dataTableFeatures,
    columns: allColumns,
    data: rows,
    getRowId: (row: TData) => getRowId(row),
    manualSorting,
    enableSortingRemoval: true,
    enableMultiSort: false,
    // Klik pertama selalu naik (A–Z, kecil–besar), juga untuk kolom angka.
    sortDescFirst: false,
    enableRowSelection: Boolean(selection),
    state: { sorting, rowSelection: selection?.rowSelection ?? EMPTY_SELECTION },
    ...(onSortingChange ? { onSortingChange } : { enableSorting: false }),
    ...(selection ? { onRowSelectionChange: selection.onRowSelectionChange } : {}),
  })

  const selectedIds = Object.keys(selection?.rowSelection ?? EMPTY_SELECTION).filter(
    (id) => selection?.rowSelection[id],
  )
  const hasFilters = filters.length > 0
  const showSkeleton = loading && data === undefined
  const failed = error !== undefined && error !== null && !showSkeleton

  let body: ReactNode
  if (failed) {
    body = <ErrorState error={error} {...(onRetry ? { onRetry } : {})} />
  } else if (!showSkeleton && rows.length === 0) {
    body = hasFilters
      ? (noResults ?? (
          <EmptyState
            title="Tidak ada data yang cocok"
            description="Ubah kata kunci atau hapus filter untuk melihat data lain."
            action={
              onClearFilters ? (
                <Button variant="outline" onClick={onClearFilters}>
                  Hapus semua filter
                </Button>
              ) : null
            }
          />
        ))
      : emptyState
  } else {
    body = (
      <div
        role="region"
        aria-label={label}
        // Bisa digulir dengan keyboard saat tabel lebih lebar dari layar (375 px). `relative`
        // menjadikan wadah ini blok acuan teks `sr-only` (position: absolute) di dalam sel, agar
        // ikut terpotong dan tidak melebarkan halaman.
        tabIndex={0}
        className="relative overflow-x-auto"
      >
        <table
          aria-busy={showSkeleton || fetching || undefined}
          className={cn(
            'w-full border-collapse text-table tabular-nums',
            fetching && 'opacity-60 transition-opacity',
          )}
        >
          <caption className="sr-only">{label}</caption>
          <thead>
            {table.getHeaderGroups().map((group) => (
              <tr key={group.id}>
                {group.headers.map((header) => {
                  const sorted = header.column.getIsSorted()
                  const canSort = Boolean(onSortingChange) && header.column.getCanSort()
                  const align = header.column.columnDef.meta?.align
                  return (
                    <th
                      key={header.id}
                      scope="col"
                      aria-sort={
                        canSort
                          ? sorted === 'asc'
                            ? 'ascending'
                            : sorted === 'desc'
                              ? 'descending'
                              : 'none'
                          : undefined
                      }
                      className={cn(
                        'border-b border-line bg-surface-page px-3 py-2.5 text-left text-caption font-semibold whitespace-nowrap text-ink-muted',
                        align === 'end' && 'text-right',
                        header.column.id === SELECT_COLUMN && 'w-10',
                      )}
                    >
                      {header.isPlaceholder ? null : canSort ? (
                        <button
                          type="button"
                          onClick={header.column.getToggleSortingHandler()}
                          className={cn(
                            '-mx-1 inline-flex cursor-pointer items-center gap-1 rounded-sm px-1 hover:text-ink',
                            align === 'end' && 'flex-row-reverse',
                          )}
                        >
                          <table.FlexRender header={header} />
                          <SortIcon sorted={sorted} />
                        </button>
                      ) : (
                        <table.FlexRender header={header} />
                      )}
                    </th>
                  )
                })}
              </tr>
            ))}
          </thead>
          <tbody>
            {showSkeleton
              ? Array.from({ length: skeletonRows }, (_, index) => (
                  <tr key={index}>
                    {allColumns.map((_column, cellIndex) => (
                      <td key={cellIndex} className="border-b border-line px-3 py-3">
                        <Skeleton className={cn('h-4', cellIndex === 0 ? 'w-32' : 'w-20')} />
                      </td>
                    ))}
                  </tr>
                ))
              : table.getRowModel().rows.map((row) => (
                  <tr
                    key={row.id}
                    data-state={row.getIsSelected() ? 'selected' : undefined}
                    className="hover:bg-surface-page/60 data-[state=selected]:bg-brand-50"
                  >
                    {row.getAllCells().map((cell) => {
                      const meta = cell.column.columnDef.meta
                      return (
                        <td
                          key={cell.id}
                          className={cn(
                            'border-b border-line px-3 py-3 whitespace-nowrap text-ink',
                            meta?.align === 'end' && 'text-right',
                            meta?.cellClassName,
                          )}
                        >
                          <table.FlexRender cell={cell} />
                        </td>
                      )
                    })}
                  </tr>
                ))}
          </tbody>
        </table>
        {showSkeleton ? (
          <LoadingRegion label={`Memuat ${label.toLowerCase()}`}>{null}</LoadingRegion>
        ) : null}
      </div>
    )
  }

  return (
    <div
      data-slot="data-table"
      className={cn(
        'flex min-w-0 flex-col overflow-hidden rounded-lg border border-line bg-surface shadow-card',
        className,
      )}
    >
      {toolbar ? (
        <div className="flex flex-wrap items-center gap-2 border-b border-line p-3">{toolbar}</div>
      ) : null}
      {hasFilters ? (
        <div className="flex flex-wrap items-center gap-2 border-b border-line px-3 py-2">
          <span className="text-caption text-ink-muted">Filter aktif:</span>
          <ul className="flex flex-wrap gap-2">
            {filters.map((filter) => (
              <li key={filter.id}>
                <span className="inline-flex h-7 items-center gap-1 rounded-full bg-brand-50 pr-1 pl-3 text-caption font-semibold text-brand-600">
                  {filter.label}
                  <button
                    type="button"
                    aria-label={`Hapus filter ${filter.label}`}
                    onClick={filter.onRemove}
                    className="flex size-5 cursor-pointer items-center justify-center rounded-full hover:bg-brand-600/10"
                  >
                    <X aria-hidden="true" className="size-3.5" />
                  </button>
                </span>
              </li>
            ))}
          </ul>
          {onClearFilters ? (
            <button
              type="button"
              onClick={onClearFilters}
              className="cursor-pointer text-caption font-semibold text-brand-600 underline underline-offset-2"
            >
              Hapus semua filter
            </button>
          ) : null}
        </div>
      ) : null}
      {selection && selectedIds.length > 0 ? (
        <div
          role="status"
          className="flex flex-wrap items-center gap-2 border-b border-line bg-brand-50 px-3 py-2"
        >
          <span className="text-table font-semibold text-ink">{selectedIds.length} dipilih</span>
          <div className="flex flex-wrap items-center gap-2">
            {selection.bulkActions(selectedIds)}
          </div>
          <Button
            variant="ghost"
            size="sm"
            className="ml-auto"
            onClick={() => {
              selection.onRowSelectionChange({})
            }}
          >
            Batalkan pilihan
          </Button>
        </div>
      ) : null}
      {body}
      {pagination && !failed && (rows.length > 0 || pagination.page > 1) ? (
        <nav
          aria-label={`Halaman ${label.toLowerCase()}`}
          className="flex flex-wrap items-center justify-between gap-2 px-3 py-2.5"
        >
          <span className="text-caption text-ink-muted">Halaman {pagination.page}</span>
          <div className="flex flex-wrap gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={!pagination.hasPrevious}
              onClick={pagination.onPrevious}
            >
              <ChevronLeft aria-hidden="true" />
              Halaman sebelumnya
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={!pagination.hasNext}
              onClick={pagination.onNext}
            >
              Halaman berikutnya
              <ChevronRight aria-hidden="true" />
            </Button>
          </div>
        </nav>
      ) : null}
    </div>
  )
}

function SortIcon({ sorted }: { readonly sorted: false | 'asc' | 'desc' }) {
  if (sorted === 'asc') return <ArrowUp aria-hidden="true" className="size-3.5" />
  if (sorted === 'desc') return <ArrowDown aria-hidden="true" className="size-3.5" />
  return <ArrowUpDown aria-hidden="true" className="size-3.5 opacity-50" />
}

const SELECT_COLUMN = '__select'

function selectionColumn<TData extends RowData>(
  rowLabel: (row: TData) => string,
): DataTableColumn<TData> {
  return {
    id: SELECT_COLUMN,
    enableSorting: false,
    header: ({ table }) => (
      <Checkbox
        aria-label="Pilih semua baris di halaman ini"
        checked={
          table.getIsAllPageRowsSelected()
            ? true
            : table.getIsSomePageRowsSelected()
              ? 'indeterminate'
              : false
        }
        onCheckedChange={(checked) => {
          table.toggleAllPageRowsSelected(checked === true)
        }}
      />
    ),
    cell: ({ row }: { row: Row<typeof dataTableFeatures, TData> }) => (
      <Checkbox
        aria-label={`Pilih ${rowLabel(row.original)}`}
        checked={row.getIsSelected()}
        onCheckedChange={(checked) => {
          row.toggleSelected(checked === true)
        }}
      />
    ),
  }
}
