import { FILE_COLUMNS, importWith, templateFor } from './import-fixtures'
import {
  carryOverMapping,
  columnSample,
  mappingFromColumns,
  mappingPayload,
  sameMapping,
  serverMappingErrors,
  validateMapping,
} from './import-mapping'
import { cellErrorMessage } from './import-messages'

const template = templateFor(false).columns

describe('pemetaan kolom', () => {
  it('dari kolom server ke field dan kembali ke body PUT', () => {
    const mapping = mappingFromColumns(FILE_COLUMNS)
    expect(mapping.nik).toBe(1)
    expect(mappingPayload(FILE_COLUMNS, { ...mapping, phone: 8 })).toEqual(
      FILE_COLUMNS.map((column) => ({
        index: column.index,
        field: column.index === 8 ? 'phone' : column.field,
      })),
    )
    expect(sameMapping(mapping, { ...mapping })).toBe(true)
    expect(sameMapping(mapping, { ...mapping, phone: 8 })).toBe(false)
  })

  it('kolom wajib kosong dan kolom yang dipakai dua kali', () => {
    const errors = validateMapping({ full_name: 0, nik: 0 }, template, FILE_COLUMNS)
    expect(errors.nik).toBe('Kolom "Nama lengkap" sudah dipakai untuk Nama lengkap.')
    expect(errors.email).toBe('Pilih kolom untuk Email kerja.')
    expect(errors.phone).toBeUndefined()
  })

  it('error 422 `columns.N.field` jatuh ke field kolom N', () => {
    const payload = mappingPayload(FILE_COLUMNS, mappingFromColumns(FILE_COLUMNS))
    expect(
      serverMappingErrors(
        [{ field: 'columns.2.field', code: 'duplicate', message: 'Dipakai dua kali.' }],
        payload,
      ),
    ).toEqual({ email: 'Dipakai dua kali.' })
  })

  it('file perbaikan: pemetaan manual dipakai lagi menurut judul kolom', () => {
    const previous = importWith({
      columns: FILE_COLUMNS.map((column) =>
        column.index === 8 ? { ...column, header: 'HP', field: 'phone' } : column,
      ),
    })
    // File baru: urutan berubah, server tidak mengenali "HP" dan menebak kolom 0 sebagai telepon.
    const next = importWith({
      columns: [
        { index: 0, header: 'HP', field: 'phone' },
        { index: 1, header: 'Nama lengkap', field: 'full_name' },
        { index: 2, header: 'Telepon', field: null },
      ],
    })
    const renamed = importWith({
      columns: [
        { index: 0, header: 'Telepon', field: 'phone' },
        { index: 1, header: 'Nama lengkap', field: 'full_name' },
      ],
    })
    expect(carryOverMapping(previous, next, template)).toMatchObject({ phone: 0, full_name: 1 })
    // Judul kolom lama tidak ada lagi: tebakan server dipakai.
    expect(carryOverMapping(previous, renamed, template)).toMatchObject({ phone: 0 })
  })

  it('contoh nilai sensitif dari file ter-mask; dari server apa adanya', () => {
    const data = importWith()
    const preview = { rows: [['Rina', '3174000000000012', 'x', '', '', '', '', '', '8500000']] }
    expect(columnSample(1, 'nik', preview, data)).toBe('••••••••0012')
    expect(columnSample(0, 'full_name', preview, data)).toBe('Rina')
    // Deretan angka panjang ter-mask walau dipetakan ke field biasa.
    expect(columnSample(1, 'phone', preview, data)).toBe('••••••••0012')
    expect(columnSample(1, 'nik', null, data)).toBe('3174********0012')
  })
})

describe('pesan error sel', () => {
  const codes = [
    'required',
    'too_long',
    'invalid_format',
    'invalid_enum',
    'duplicate',
    'duplicate_in_file',
    'not_found',
    'ambiguous',
    'out_of_scope',
    'nik_mangled',
    'manager_invalid',
    'below_min_wage',
    'save_failed',
  ]

  it.each(codes)('kode %s punya pesan Indonesia sendiri', (code) => {
    const message = cellErrorMessage(
      { field: 'branch', code, message: 'SERVER.' },
      template.find((column) => column.field === 'branch'),
    )
    expect(message).not.toBe('SERVER.')
    expect(message).toMatch(/\.$/)
  })

  it('`invalid` dan kode baru memakai pesan server', () => {
    expect(cellErrorMessage({ field: 'nik', code: 'invalid', message: 'NIK tidak valid.' })).toBe(
      'NIK tidak valid.',
    )
    expect(cellErrorMessage({ field: 'nik', code: 'x', message: '' })).toBe('Nilai tidak valid.')
  })

  it('format dan pilihan dari template', () => {
    const column = template.find((item) => item.field === 'contract_type')
    expect(
      cellErrorMessage({ field: 'contract_type', code: 'invalid_enum', message: '' }, column),
    ).toBe('Nilai tidak dikenali. Pilihan: PKWTT, PKWT, Probation.')
  })
})
