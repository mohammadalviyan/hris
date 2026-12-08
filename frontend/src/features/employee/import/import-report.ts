/**
 * Laporan hasil impor yang diunduh (CSV dibuat di browser dari `GET /employees/imports/{id}`):
 * nomor baris, status, keterangan error per sel, lalu nilai kolom yang dipetakan. NIK, NPWP, dan
 * rekening ter-mask seperti dari API; gaji tidak pernah dikirim balik sehingga kosong. Pemisah
 * titik koma dan BOM UTF-8, sama dengan template.
 */
import { toCsv } from './csv'
import type { EmployeeImport, ImportField, ImportRow, ImportTemplateColumn } from './import-api'
import { cellErrorMessage } from './import-messages'

export const ROW_STATUS_LABEL: Readonly<Record<ImportRow['status'], string>> = {
  pending: 'Belum diperiksa',
  valid: 'Valid',
  invalid: 'Bermasalah',
  created: 'Ditambahkan',
  failed: 'Gagal disimpan',
}

/** Field yang dipetakan, berurutan seperti template; dipakai tabel dan laporan. */
export function mappedFields(
  data: EmployeeImport,
  template: readonly ImportTemplateColumn[],
): ImportTemplateColumn[] {
  const mapped = new Set(data.columns.map((column) => column.field))
  return template.filter((column) => mapped.has(column.field))
}

export function rowErrorSummary(row: ImportRow, template: readonly ImportTemplateColumn[]): string {
  return row.errors
    .map((error) => {
      const column = template.find((item) => item.field === (error.field as ImportField))
      const message = cellErrorMessage(error, column)
      return column ? `${column.header}: ${message}` : message
    })
    .join('; ')
}

export function reportCsv(data: EmployeeImport, template: readonly ImportTemplateColumn[]): string {
  const fields = mappedFields(data, template)
  // Titik koma seperti template: Excel berbahasa Indonesia memisah daftar dengan `;`.
  return toCsv(
    [
      ['Baris', 'Status', 'Keterangan', ...fields.map((field) => field.header)],
      ...data.rows.map((row) => [
        String(row.line),
        ROW_STATUS_LABEL[row.status],
        rowErrorSummary(row, template),
        ...fields.map((field) => row.values[field.field] ?? ''),
      ]),
    ],
    ';',
  )
}

export function reportFileName(data: EmployeeImport): string {
  const base = data.file_name.replace(/\.csv$/i, '').replace(/[^\w.-]+/g, '-')
  return `laporan-impor-${base === '' ? 'karyawan' : base}.csv`
}
