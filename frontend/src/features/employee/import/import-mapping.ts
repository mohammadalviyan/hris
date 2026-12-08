/**
 * Pemetaan kolom impor (K04) di klien: field impor → indeks kolom file. Server menebak pemetaan
 * awal dari judul kolom; layar hanya menampilkannya, memeriksa kolom wajib, dan mengirim
 * pemetaan lengkap lewat `PUT /employees/imports/{id}/mapping`.
 */
import type {
  EmployeeImport,
  ImportColumn,
  ImportField,
  ImportRow,
  ImportTemplateColumn,
} from './import-api'

/** Field impor → indeks kolom file (mulai 0). Field tanpa entri = tidak dipetakan. */
export type FieldMapping = Readonly<Partial<Record<ImportField, number>>>

export function mappingFromColumns(columns: readonly ImportColumn[]): FieldMapping {
  const result: Partial<Record<ImportField, number>> = {}
  for (const column of columns) {
    if (column.field !== null && !(column.field in result)) result[column.field] = column.index
  }
  return result
}

/** Body `PUT mapping`: satu entri per kolom file, `null` untuk kolom yang diabaikan. */
export function mappingPayload(
  columns: readonly ImportColumn[],
  mapping: FieldMapping,
): { index: number; field: ImportField | null }[] {
  const byIndex = new Map<number, ImportField>()
  for (const [field, index] of Object.entries(mapping) as [ImportField, number | undefined][]) {
    if (index !== undefined) byIndex.set(index, field)
  }
  return columns.map((column) => ({
    index: column.index,
    field: byIndex.get(column.index) ?? null,
  }))
}

export function sameMapping(a: FieldMapping, b: FieldMapping): boolean {
  const keys = new Set([...Object.keys(a), ...Object.keys(b)] as ImportField[])
  return [...keys].every((key) => a[key] === b[key])
}

export type MappingErrors = Readonly<Partial<Record<ImportField, string>>>

/** Kolom wajib yang belum dipetakan, dan kolom file yang dipilih untuk dua field. */
export function validateMapping(
  mapping: FieldMapping,
  template: readonly ImportTemplateColumn[],
  columns: readonly ImportColumn[],
): MappingErrors {
  const errors: Partial<Record<ImportField, string>> = {}
  const seen = new Map<number, ImportTemplateColumn>()
  for (const field of template) {
    const index = mapping[field.field]
    if (index === undefined) {
      if (field.required) errors[field.field] = `Pilih kolom untuk ${field.header}.`
      continue
    }
    const first = seen.get(index)
    if (first) {
      errors[field.field] =
        `Kolom "${columnName(columns, index)}" sudah dipakai untuk ${first.header}.`
      continue
    }
    seen.set(index, field)
  }
  return errors
}

/** Error 422 dari `PUT mapping` (`columns.N.field`) ke field impor kolom N. */
export function serverMappingErrors(
  errors: readonly { field: string; code: string; message: string }[],
  payload: readonly { index: number; field: ImportField | null }[],
): MappingErrors {
  const result: Partial<Record<ImportField, string>> = {}
  for (const error of errors) {
    const match = /^columns\.(\d+)\./.exec(error.field)
    const field = match ? payload[Number(match[1])]?.field : undefined
    if (field) result[field] = error.message
  }
  return result
}

export function columnName(columns: readonly ImportColumn[], index: number): string {
  const header = columns.find((column) => column.index === index)?.header.trim() ?? ''
  return header === '' ? `Kolom ${String(index + 1)}` : header
}

/** Kolom file yang tidak dipetakan ke field mana pun (diabaikan saat impor). */
export function ignoredColumns(
  columns: readonly ImportColumn[],
  mapping: FieldMapping,
): ImportColumn[] {
  const used = new Set(Object.values(mapping))
  return columns.filter((column) => !used.has(column.index))
}

/**
 * Unggah ulang file perbaikan: field yang di file sebelumnya dipetakan ke kolom berjudul X
 * dipetakan lagi ke kolom berjudul X di file baru (bila ada), agar pemetaan manual tidak hilang.
 * Field lain memakai tebakan server untuk file baru.
 */
export function carryOverMapping(
  previous: EmployeeImport,
  next: EmployeeImport,
  template: readonly ImportTemplateColumn[],
): FieldMapping {
  const known = new Set(template.map((column) => column.field))
  const previousMapping = mappingFromColumns(previous.columns)
  const result: Partial<Record<ImportField, number>> = { ...mappingFromColumns(next.columns) }
  const byHeader = new Map(
    next.columns.map((column) => [column.header.trim().toLowerCase(), column.index]),
  )
  for (const [field, index] of Object.entries(previousMapping) as [ImportField, number][]) {
    if (!known.has(field)) continue
    const header = previous.columns.find((column) => column.index === index)?.header
    const target = header === undefined ? undefined : byHeader.get(header.trim().toLowerCase())
    if (target === undefined) continue
    // Kolom yang sudah ditebak server untuk field lain dilepas agar tidak dipakai dua kali.
    for (const [other, otherIndex] of Object.entries(result) as [ImportField, number][]) {
      if (otherIndex === target && other !== field) Reflect.deleteProperty(result, other)
    }
    result[field] = target
  }
  return result
}

/** Field yang nilainya sensitif; contoh dari file ditampilkan ter-mask seperti di API. */
const SENSITIVE: ReadonlySet<ImportField> = new Set([
  'nik',
  'npwp',
  'bank_account_number',
  'base_salary',
])

/**
 * Contoh nilai kolom untuk layar pemetaan. Dari file lokal bila ada; kalau tidak (halaman dimuat
 * ulang), dari nilai baris server untuk field yang sudah dipetakan ke kolom itu. Nilai untuk field
 * sensitif, atau deretan angka panjang yang tampak seperti NIK/rekening, ter-mask.
 */
export function columnSample(
  index: number,
  field: ImportField,
  local: LocalPreview | null,
  serverImport: EmployeeImport,
): string | null {
  let value: string | null = null
  if (local) {
    const row = local.rows.find((candidate) => (candidate[index] ?? '').trim() !== '')
    value = row ? (row[index] ?? '').trim() : null
  } else {
    const serverField = serverImport.columns.find((column) => column.index === index)?.field
    if (serverField) value = firstValue(serverImport.rows, serverField)
    // Nilai server sudah ter-mask sesuai aturan API.
    return value
  }
  if (value === null) return null
  return SENSITIVE.has(field) || /^\d{8,}$/.test(value) ? maskValue(value) : value
}

function firstValue(rows: readonly ImportRow[], field: ImportField): string | null {
  for (const row of rows) {
    const value = row.values[field]
    if (typeof value === 'string' && value !== '') return value
  }
  return null
}

export function maskValue(value: string): string {
  if (value.length <= 4) return '••••'
  return `${'•'.repeat(Math.min(value.length - 4, 8))}${value.slice(-4)}`
}

/** Isi file yang dibaca di browser, hanya untuk contoh nilai di layar pemetaan. */
export interface LocalPreview {
  readonly rows: readonly (readonly string[])[]
}
