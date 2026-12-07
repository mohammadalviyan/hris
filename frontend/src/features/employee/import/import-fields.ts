/**
 * Kolom impor karyawan (K04) dan pemetaan kolom file → kolom impor. Kunci kolom (`key`) adalah
 * nama kolom yang dikirim ke server; label, contoh, dan alias untuk layar dan pencocokan otomatis.
 */

export type ImportFieldGroup = 'pribadi' | 'pekerjaan' | 'pajak' | 'gaji'

export interface ImportField {
  readonly key: string
  readonly label: string
  readonly required: boolean
  readonly group: ImportFieldGroup
  /** Format singkat untuk panduan kolom, mis. "16 digit". */
  readonly format: string
  /** Nilai contoh di panduan; bukan data nyata. */
  readonly example: string
  /** Nama kolom lain yang dicocokkan otomatis (dinormalisasi, lihat `normalizeHeader`). */
  readonly aliases: readonly string[]
  /** Nilai contoh dari file ditampilkan ter-mask (NIK, NPWP, rekening, gaji). */
  readonly sensitive?: boolean
}

export const IMPORT_FIELDS: readonly ImportField[] = [
  {
    key: 'full_name',
    label: 'Nama lengkap',
    required: true,
    group: 'pribadi',
    format: 'Sesuai KTP',
    example: 'Rina Kartika',
    aliases: ['nama', 'nama karyawan', 'name'],
  },
  {
    key: 'nik',
    label: 'NIK',
    required: true,
    group: 'pribadi',
    format: '16 digit',
    example: '3174000000000000',
    aliases: ['no ktp', 'nomor ktp', 'nik ktp'],
    sensitive: true,
  },
  {
    key: 'email',
    label: 'Email kerja',
    required: true,
    group: 'pribadi',
    format: 'Unik per perusahaan',
    example: 'rina.kartika@contoh.co.id',
    aliases: ['email', 'surel', 'e-mail'],
  },
  {
    key: 'employee_number',
    label: 'No. karyawan',
    required: false,
    group: 'pribadi',
    format: 'Huruf, angka, . / - _',
    example: 'NT-0101',
    aliases: ['nomor karyawan', 'nip', 'no karyawan', 'id karyawan'],
  },
  {
    key: 'phone',
    label: 'No. HP',
    required: false,
    group: 'pribadi',
    format: 'Angka, boleh diawali +62',
    example: '081200000000',
    aliases: ['telepon', 'no telepon', 'hp', 'nomor hp', 'phone'],
  },
  {
    key: 'birth_place',
    label: 'Tempat lahir',
    required: false,
    group: 'pribadi',
    format: 'Teks',
    example: 'Bandung',
    aliases: [],
  },
  {
    key: 'birth_date',
    label: 'Tanggal lahir',
    required: false,
    group: 'pribadi',
    format: 'TTTT-BB-HH',
    example: '1995-04-17',
    aliases: ['tgl lahir'],
  },
  {
    key: 'gender',
    label: 'Jenis kelamin',
    required: false,
    group: 'pribadi',
    format: 'L atau P',
    example: 'P',
    aliases: ['jk', 'gender'],
  },
  {
    key: 'religion',
    label: 'Agama',
    required: false,
    group: 'pribadi',
    format: 'Islam, Kristen, Katolik, Hindu, Buddha, Konghucu, Lainnya',
    example: 'Islam',
    aliases: [],
  },
  {
    key: 'marital_status',
    label: 'Status perkawinan',
    required: false,
    group: 'pribadi',
    format: 'Belum kawin, Kawin, Cerai hidup, Cerai mati',
    example: 'Kawin',
    aliases: ['status kawin', 'status pernikahan'],
  },
  {
    key: 'address',
    label: 'Alamat',
    required: false,
    group: 'pribadi',
    format: 'Teks',
    example: 'Jl. Merdeka No. 1, Bandung',
    aliases: ['alamat ktp', 'alamat domisili'],
  },
  {
    key: 'join_date',
    label: 'Tanggal masuk',
    required: true,
    group: 'pekerjaan',
    format: 'TTTT-BB-HH',
    example: '2027-01-04',
    aliases: ['tgl masuk', 'tanggal bergabung', 'join date'],
  },
  {
    key: 'entity',
    label: 'Entitas',
    required: true,
    group: 'pekerjaan',
    format: 'Nama entitas seperti di Organisasi',
    example: 'PT Nusantara Teknologi',
    aliases: ['pt', 'perusahaan', 'entitas legal'],
  },
  {
    key: 'branch',
    label: 'Cabang',
    required: true,
    group: 'pekerjaan',
    format: 'Nama cabang seperti di Organisasi',
    example: 'Kantor Pusat Jakarta',
    aliases: ['kantor', 'lokasi'],
  },
  {
    key: 'department',
    label: 'Departemen',
    required: false,
    group: 'pekerjaan',
    format: 'Nama departemen',
    example: 'Keuangan',
    aliases: ['divisi', 'bagian'],
  },
  {
    key: 'position',
    label: 'Jabatan',
    required: false,
    group: 'pekerjaan',
    format: 'Nama jabatan',
    example: 'Staf Akuntansi',
    aliases: ['posisi'],
  },
  {
    key: 'grade',
    label: 'Grade',
    required: false,
    group: 'pekerjaan',
    format: 'Nama grade',
    example: 'G3',
    aliases: ['golongan'],
  },
  {
    key: 'manager_employee_number',
    label: 'No. karyawan atasan',
    required: false,
    group: 'pekerjaan',
    format: 'No. karyawan yang sudah ada',
    example: 'NT-0001',
    aliases: ['atasan', 'nip atasan', 'nomor karyawan atasan'],
  },
  {
    key: 'work_pattern',
    label: 'Pola kerja',
    required: false,
    group: 'pekerjaan',
    format: '5 hari atau 6 hari (bawaan 5 hari)',
    example: '5 hari',
    aliases: ['hari kerja'],
  },
  {
    key: 'contract_type',
    label: 'Status kerja',
    required: true,
    group: 'pekerjaan',
    format: 'PKWTT, PKWT, atau Probation',
    example: 'PKWT',
    aliases: ['jenis kontrak', 'tipe kontrak', 'status karyawan', 'kontrak'],
  },
  {
    key: 'contract_start_date',
    label: 'Mulai kontrak',
    required: false,
    group: 'pekerjaan',
    format: 'TTTT-BB-HH (bawaan tanggal masuk)',
    example: '2027-01-04',
    aliases: ['tanggal mulai kontrak', 'awal kontrak'],
  },
  {
    key: 'contract_end_date',
    label: 'Akhir kontrak',
    required: false,
    group: 'pekerjaan',
    format: 'TTTT-BB-HH, wajib untuk PKWT dan Probation',
    example: '2027-12-31',
    aliases: ['tanggal akhir kontrak', 'selesai kontrak'],
  },
  {
    key: 'npwp',
    label: 'NPWP',
    required: false,
    group: 'pajak',
    format: '16 digit',
    example: '0000000000000000',
    aliases: ['no npwp', 'nomor npwp'],
    sensitive: true,
  },
  {
    key: 'ptkp_status',
    label: 'Status PTKP',
    required: false,
    group: 'pajak',
    format: 'TK/0 sampai K/3',
    example: 'K/1',
    aliases: ['ptkp'],
  },
  {
    key: 'bank_code',
    label: 'Bank',
    required: false,
    group: 'pajak',
    format: 'Kode bank 3 digit',
    example: '014',
    aliases: ['kode bank', 'nama bank'],
  },
  {
    key: 'bank_account_number',
    label: 'No. rekening',
    required: false,
    group: 'pajak',
    format: 'Angka',
    example: '0000000000',
    aliases: ['rekening', 'nomor rekening', 'no rek'],
    sensitive: true,
  },
  {
    key: 'bank_account_name',
    label: 'Nama pemilik rekening',
    required: false,
    group: 'pajak',
    format: 'Teks',
    example: 'Rina Kartika',
    aliases: ['atas nama', 'nama rekening'],
  },
  {
    key: 'base_salary',
    label: 'Gaji pokok',
    required: false,
    group: 'gaji',
    format: 'Rupiah penuh tanpa titik, mis. 8500000',
    example: '8500000',
    aliases: ['gaji', 'gapok', 'gaji pokok bulanan'],
    sensitive: true,
  },
]

/**
 * Kolom yang boleh dipetakan. Gaji hanya untuk yang boleh mengisi gaji saat menambah karyawan
 * (Super Admin, sama dengan K03); HR Admin tidak pernah melihat kolom itu.
 */
export function importFieldsFor(includeSalary: boolean): readonly ImportField[] {
  return includeSalary ? IMPORT_FIELDS : IMPORT_FIELDS.filter((field) => field.group !== 'gaji')
}

/** Nama kolom dibandingkan tanpa beda huruf besar, spasi, titik, garis bawah, atau tanda hubung. */
export function normalizeHeader(value: string): string {
  return value
    .normalize('NFKD')
    .replace(/[̀-ͯ]/g, '')
    .toLowerCase()
    .replace(/\(.*?\)|\*/g, '')
    .replace(/[^a-z0-9]/g, '')
}

/** Peta kolom impor → nama kolom di file (persis seperti di file); `null` = tidak dipakai. */
export type ColumnMapping = Readonly<Record<string, string | null>>

/**
 * Cocokkan kolom file ke kolom impor menurut kunci, label, lalu alias. `previous` (pemetaan saat
 * file sebelumnya diunggah) didahulukan bila nama kolomnya masih ada, agar unggah ulang file
 * perbaikan tidak membuang pemetaan manual. Satu kolom file hanya dipakai sekali.
 */
export function autoMatch(
  headers: readonly string[],
  fields: readonly ImportField[],
  previous: ColumnMapping = {},
): ColumnMapping {
  const used = new Set<string>()
  const result: Record<string, string | null> = {}
  const byNormalized = new Map<string, string>()
  for (const header of headers) {
    const key = normalizeHeader(header)
    if (key !== '' && !byNormalized.has(key)) byNormalized.set(key, header)
  }

  for (const field of fields) {
    const kept = previous[field.key]
    if (kept && headers.includes(kept) && !used.has(kept)) {
      result[field.key] = kept
      used.add(kept)
    }
  }
  for (const field of fields) {
    if (field.key in result) continue
    const candidates = [field.key, field.label, ...field.aliases].map(normalizeHeader)
    const header = candidates
      .map((candidate) => byNormalized.get(candidate))
      .find((match): match is string => match !== undefined && !used.has(match))
    result[field.key] = header ?? null
    if (header) used.add(header)
  }
  return result
}

export type MappingErrors = Readonly<Record<string, string>>

/** Kolom wajib yang belum dipetakan, dan kolom file yang dipakai dua kali. */
export function validateMapping(
  mapping: ColumnMapping,
  fields: readonly ImportField[],
): MappingErrors {
  const errors: Record<string, string> = {}
  const seen = new Map<string, ImportField>()
  for (const field of fields) {
    const header = mapping[field.key] ?? null
    if (header === null) {
      if (field.required) errors[field.key] = `Pilih kolom untuk ${field.label}.`
      continue
    }
    const first = seen.get(header)
    if (first) {
      errors[field.key] = `Kolom "${header}" sudah dipakai untuk ${first.label}.`
      continue
    }
    seen.set(header, field)
  }
  return errors
}

/** Kolom file yang tidak dipetakan ke kolom impor mana pun (diabaikan saat impor). */
export function unmappedHeaders(headers: readonly string[], mapping: ColumnMapping): string[] {
  const used = new Set(Object.values(mapping).filter((value): value is string => value !== null))
  return headers.filter((header) => header.trim() !== '' && !used.has(header))
}

/** Kolom file yang tampaknya berisi gaji, untuk menjelaskan mengapa kolom itu diabaikan. */
export function looksLikeSalary(header: string): boolean {
  const salary = IMPORT_FIELDS.find((field) => field.key === 'base_salary')
  const names = salary ? [salary.key, salary.label, ...salary.aliases].map(normalizeHeader) : []
  return names.includes(normalizeHeader(header))
}

/**
 * Data file disusun ulang dengan nama kolom impor: hanya kolom yang dipetakan, urutan
 * `fields`. Kolom yang tidak dipetakan (termasuk gaji bagi HR Admin) tidak ikut terkirim.
 */
export function applyMapping(
  headers: readonly string[],
  rows: readonly (readonly string[])[],
  mapping: ColumnMapping,
  fields: readonly ImportField[],
): { header: string[]; rows: string[][] } {
  const columns = fields
    .map((field) => ({ key: field.key, index: headers.indexOf(mapping[field.key] ?? '\u0000') }))
    .filter((column) => column.index >= 0)
  return {
    header: columns.map((column) => column.key),
    rows: rows.map((row) => columns.map((column) => (row[column.index] ?? '').trim())),
  }
}

/** Isi template CSV: satu baris judul dengan label kolom (dicocokkan otomatis saat diunggah). */
export function templateRows(fields: readonly ImportField[]): string[][] {
  return [fields.map((field) => (field.required ? `${field.label} *` : field.label))]
}

/** Nilai contoh dari file untuk layar pemetaan; kolom sensitif ter-mask. */
export function maskSample(value: string, sensitive: boolean): string {
  const trimmed = value.trim()
  if (!sensitive || trimmed === '') return trimmed
  if (trimmed.length <= 4) return '••••'
  return `${'•'.repeat(Math.min(trimmed.length - 4, 8))}${trimmed.slice(-4)}`
}
