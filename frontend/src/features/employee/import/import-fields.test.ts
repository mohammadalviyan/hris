import {
  applyMapping,
  autoMatch,
  importFieldsFor,
  maskSample,
  normalizeHeader,
  templateRows,
  unmappedHeaders,
  validateMapping,
} from './import-fields'

const hrFields = importFieldsFor(false)
const allFields = importFieldsFor(true)

describe('kolom per peran', () => {
  it('kolom gaji hanya untuk yang boleh mengisi gaji', () => {
    expect(allFields.map((field) => field.key)).toContain('base_salary')
    expect(hrFields.map((field) => field.key)).not.toContain('base_salary')
  })

  it('template memakai label kolom dan menandai kolom wajib', () => {
    const [header = []] = templateRows(hrFields)
    expect(header).toContain('Nama lengkap *')
    expect(header).toContain('No. karyawan')
    expect(header).not.toContain('Gaji pokok')
  })
})

describe('autoMatch', () => {
  it('mencocokkan kunci, label, label template, dan alias tanpa beda huruf/spasi', () => {
    expect(normalizeHeader('No. Karyawan')).toBe('nokaryawan')
    expect(normalizeHeader('Nama lengkap *')).toBe('namalengkap')
    const mapping = autoMatch(
      ['Nama Lengkap *', 'No KTP', 'E-mail', 'join_date', 'PT', 'Kantor', 'Kontrak', 'Hobi'],
      hrFields,
    )
    expect(mapping).toMatchObject({
      full_name: 'Nama Lengkap *',
      nik: 'No KTP',
      email: 'E-mail',
      join_date: 'join_date',
      entity: 'PT',
      branch: 'Kantor',
      contract_type: 'Kontrak',
      phone: null,
    })
  })

  it('satu kolom file hanya dipakai sekali', () => {
    // "Nama" alias nama lengkap; nama pemilik rekening tidak boleh ikut memakainya.
    const mapping = autoMatch(['Nama'], hrFields)
    expect(mapping.full_name).toBe('Nama')
    expect(mapping.bank_account_name).toBeNull()
  })

  it('pemetaan manual sebelumnya dipakai lagi saat file perbaikan diunggah', () => {
    const previous = { ...autoMatch(['Nama', 'Kolom X'], hrFields), nik: 'Kolom X' }
    const next = autoMatch(['Kolom X', 'Nama', 'Email'], hrFields, previous)
    expect(next.nik).toBe('Kolom X')
    expect(next.full_name).toBe('Nama')
    expect(next.email).toBe('Email')
  })
})

describe('validateMapping', () => {
  it('kolom wajib yang belum dipetakan dan kolom yang dipakai dua kali', () => {
    const mapping = { ...autoMatch(['Nama', 'NIK'], hrFields), email: 'NIK' }
    const errors = validateMapping(mapping, hrFields)
    expect(errors.email).toBe('Kolom "NIK" sudah dipakai untuk NIK.')
    expect(errors.join_date).toBe('Pilih kolom untuk Tanggal masuk.')
    expect(errors.full_name).toBeUndefined()
    expect(errors.phone).toBeUndefined()
  })
})

describe('applyMapping', () => {
  it('hanya kolom yang dipetakan dikirim, dengan nama kolom impor', () => {
    const headers = ['Gaji', 'Nama', 'Hobi']
    const mapping = autoMatch(headers, hrFields)
    expect(unmappedHeaders(headers, mapping)).toEqual(['Gaji', 'Hobi'])
    expect(applyMapping(headers, [['9000000', ' Rina ', 'catur']], mapping, hrFields)).toEqual({
      header: ['full_name'],
      rows: [['Rina']],
    })
  })
})

describe('maskSample', () => {
  it('nilai sensitif hanya menampilkan 4 digit terakhir', () => {
    expect(maskSample('3174000000000012', true)).toBe('••••••••0012')
    expect(maskSample('123', true)).toBe('••••')
    expect(maskSample('Rina', false)).toBe('Rina')
  })
})
