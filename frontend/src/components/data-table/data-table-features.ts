import {
  type CellData,
  type ColumnDef,
  createColumnHelper,
  createSortedRowModel,
  type RowData,
  rowSelectionFeature,
  rowSortingFeature,
  sortFn_alphanumeric,
  sortFn_basic,
  sortFn_text,
  type TableFeatures,
  tableFeatures,
} from '@tanstack/react-table'

/**
 * Fitur TanStack Table yang dipakai `DataTable`: sort (server atau klien) dan pilih banyak.
 * Paginasi tidak memakai fitur tabel karena API memakai cursor (`docs/04-api.md`).
 */
export const dataTableFeatures = tableFeatures({
  rowSortingFeature,
  sortedRowModel: createSortedRowModel(),
  sortFns: { alphanumeric: sortFn_alphanumeric, text: sortFn_text, basic: sortFn_basic },
  rowSelectionFeature,
})

export type DataTableFeatures = typeof dataTableFeatures

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- kolom berbeda tipe nilai dalam satu daftar
export type DataTableColumn<TData extends RowData> = ColumnDef<DataTableFeatures, TData, any>

/** Pembuat kolom bertipe: `const col = dataTableColumns<Employee>()`, lalu `col.accessor(...)`. */
export function dataTableColumns<TData extends RowData>() {
  return createColumnHelper<DataTableFeatures, TData>()
}

/* eslint-disable @typescript-eslint/no-unused-vars -- parameter tipe harus sama dengan deklarasi asli agar bisa digabung */
declare module '@tanstack/react-table' {
  interface ColumnMeta<
    TFeatures extends TableFeatures,
    TData extends RowData,
    TValue extends CellData,
  > {
    /** `end` untuk angka dan Rupiah (rata kanan). */
    readonly align?: 'start' | 'end'
    /** Kelas tambahan untuk sel, mis. lebar minimum. */
    readonly cellClassName?: string
  }
}
/* eslint-enable @typescript-eslint/no-unused-vars */
