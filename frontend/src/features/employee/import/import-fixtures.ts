/** Data tiruan K04 untuk test: template, impor, dan API impor. */
import type { Me } from '@/features/access/menu'
import { type Handler, json } from '@/test/fake-api'

import { formApi } from '../form/form-fixtures'
import type {
  EmployeeImport,
  ImportColumn,
  ImportRow,
  ImportTemplate,
  ImportTemplateColumn,
} from './import-api'

export const IMPORT_ID = '0193a5d2-0000-7000-8000-0000000001a1'
export const NEXT_IMPORT_ID = '0193a5d2-0000-7000-8000-0000000001a2'
export const IMPORTS = '/api/v1/employees/imports'
export const IMPORT_PATH = `${IMPORTS}/${IMPORT_ID}`

const column = (
  field: ImportTemplateColumn['field'],
  header: string,
  required: boolean,
  format: string,
): ImportTemplateColumn => ({ field, header, required, format, example: 'contoh' })

const HR_COLUMNS: ImportTemplateColumn[] = [
  column('full_name', 'Nama lengkap', true, 'Sesuai KTP'),
  column('nik', 'NIK', true, '16 digit angka'),
  column('email', 'Email kerja', true, 'Alamat email'),
  column('join_date', 'Tanggal masuk', true, 'TTTT-BB-HH'),
  column('entity', 'Entitas', true, 'Nama legal entitas'),
  column('branch', 'Cabang', true, 'Nama cabang'),
  column('work_pattern', 'Pola kerja', true, '5 hari atau 6 hari'),
  column('contract_type', 'Status kerja', true, 'PKWTT, PKWT, Probation'),
  column('phone', 'No. HP', false, 'Angka'),
  column('npwp', 'NPWP', false, '16 digit angka'),
  column('manager_employee_number', 'No. karyawan atasan', false, 'No. karyawan'),
]

export function templateFor(includeSalary: boolean): ImportTemplate {
  return {
    columns: includeSalary
      ? [...HR_COLUMNS, column('base_salary', 'Gaji pokok', false, 'Rupiah penuh')]
      : HR_COLUMNS,
    max_rows: 2000,
    max_bytes: 2 * 1024 * 1024,
  }
}

/** Kolom file: 8 kolom wajib dalam urutan template, lalu kolom tambahan. */
export const FILE_COLUMNS: ImportColumn[] = [
  { index: 0, header: 'Nama lengkap', field: 'full_name' },
  { index: 1, header: 'NIK', field: 'nik' },
  { index: 2, header: 'Email kerja', field: 'email' },
  { index: 3, header: 'Tanggal masuk', field: 'join_date' },
  { index: 4, header: 'Entitas', field: 'entity' },
  { index: 5, header: 'Cabang', field: 'branch' },
  { index: 6, header: 'Pola kerja', field: 'work_pattern' },
  { index: 7, header: 'Status kerja', field: 'contract_type' },
  { index: 8, header: 'Gaji', field: null },
]

export const CSV_HEADER = FILE_COLUMNS.map((item) => item.header).join(',')

export const csvFile = (content: string, name = 'karyawan.csv') =>
  new File([content], name, { type: 'text/csv' })

const values = (name: string, nik: string): ImportRow['values'] => ({
  full_name: name,
  nik,
  email: `${name.split(' ')[0]?.toLowerCase() ?? 'x'}@contoh.co.id`,
  join_date: '2027-01-04',
  entity: 'PT Nusantara Teknologi',
  branch: 'Jakarta',
  work_pattern: '5 hari',
  contract_type: 'PKWTT',
})

export const validRow = (line: number, name = 'Rina Kartika'): ImportRow => ({
  line,
  status: 'valid',
  values: values(name, '3174********0012'),
  errors: [],
  employee_id: null,
})

export const invalidRow: ImportRow = {
  line: 3,
  status: 'invalid',
  values: { ...values('Budi Santoso', '3.17E+15'), branch: 'Bandungg' },
  errors: [
    { field: 'nik', code: 'nik_mangled', message: 'NIK rusak.' },
    { field: 'branch', code: 'not_found', message: 'Cabang tidak ditemukan.' },
    { field: 'manager_employee_number', code: 'manager_invalid', message: 'Atasan bermasalah.' },
  ],
  employee_id: null,
}

export function importWith(overrides: Partial<EmployeeImport> = {}): EmployeeImport {
  const rows = overrides.rows ?? [validRow(2), invalidRow]
  const count = (status: ImportRow['status']) => rows.filter((row) => row.status === status).length
  return {
    id: IMPORT_ID,
    file_name: 'karyawan.csv',
    status: 'validated',
    delimiter: ',',
    columns: FILE_COLUMNS,
    missing_fields: [],
    counts: {
      total: rows.length,
      pending: count('pending'),
      valid: count('valid'),
      invalid: count('invalid'),
      created: count('created'),
      failed: count('failed'),
    },
    rows,
    created_at: '2026-12-07T10:00:00+07:00',
    expires_at: '2026-12-08T10:00:00+07:00',
    committed_at: null,
    ...overrides,
  }
}

export function committedImport(): EmployeeImport {
  return importWith({
    status: 'committed',
    committed_at: '2026-12-07T10:05:00+07:00',
    rows: [
      { ...validRow(2), status: 'created', employee_id: '0193a5d2-0000-7000-8000-0000000000e9' },
      invalidRow,
      {
        ...validRow(4, 'Citra Dewi'),
        status: 'failed',
        errors: [{ field: 'row', code: 'save_failed', message: 'NIK sudah dipakai.' }],
      },
    ],
  })
}

export function importApi(me: Me, overrides: Record<string, Handler | Handler[]> = {}) {
  return formApi(me, {
    [`GET ${IMPORTS}/template`]: json(templateFor(me.roles.includes('super_admin'))),
    [`POST ${IMPORTS}`]: json(importWith(), 201),
    [`GET ${IMPORT_PATH}`]: json(importWith()),
    [`DELETE ${IMPORT_PATH}`]: () => new Response(null, { status: 204 }),
    ...overrides,
  })
}
