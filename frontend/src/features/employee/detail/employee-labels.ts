/** Label tampilan untuk nilai enum karyawan (`schema.gen.ts`) dan helper format K02. */
import type { components } from '@/api/schema.gen'
import { DEFAULT_TIME_ZONE } from '@/lib/format'

import type { ContractType, DocumentType, MissingField } from './employee-api'

type Schemas = components['schemas']

export const GENDER_LABELS: Readonly<Record<Schemas['Gender'], string>> = {
  male: 'Laki-laki',
  female: 'Perempuan',
}

export const RELIGION_LABELS: Readonly<Record<Schemas['Religion'], string>> = {
  islam: 'Islam',
  protestant: 'Kristen',
  catholic: 'Katolik',
  hindu: 'Hindu',
  buddhist: 'Buddha',
  confucian: 'Konghucu',
  other: 'Lainnya',
}

export const MARITAL_LABELS: Readonly<Record<Schemas['MaritalStatus'], string>> = {
  single: 'Belum menikah',
  married: 'Menikah',
  divorced: 'Cerai hidup',
  widowed: 'Cerai mati',
}

export const CONTRACT_TYPE_LABELS: Readonly<Record<ContractType, string>> = {
  pkwtt: 'PKWTT (tetap)',
  pkwt: 'PKWT (kontrak)',
  probation: 'Masa percobaan',
}

export const WORK_PATTERN_LABELS: Readonly<Record<Schemas['WorkPattern'], string>> = {
  '5_day': '5 hari kerja',
  '6_day': '6 hari kerja',
}

export const FAMILY_RELATION_LABELS: Readonly<Record<Schemas['FamilyRelation'], string>> = {
  spouse: 'Suami/istri',
  child: 'Anak',
  parent: 'Orang tua',
  sibling: 'Saudara kandung',
  other: 'Lainnya',
}

export const DOCUMENT_TYPE_LABELS: Readonly<Record<DocumentType, string>> = {
  ktp: 'KTP',
  kk: 'Kartu keluarga',
  npwp: 'NPWP',
  ijazah: 'Ijazah',
  certificate: 'Sertifikat',
  health: 'Surat keterangan sehat',
  other: 'Lainnya',
}

export const MISSING_FIELD_LABELS: Readonly<Record<MissingField, string>> = {
  birth_date: 'tanggal lahir',
  gender: 'jenis kelamin',
  marital_status: 'status pernikahan',
  address: 'alamat',
  tax_profile: 'profil pajak',
  bpjs: 'data BPJS',
  bank_account: 'rekening bank',
}

/** Kode bank 3 digit (kliring BI) yang umum; kode lain tampil apa adanya. */
const BANK_NAMES: Readonly<Record<string, string>> = {
  '002': 'BRI',
  '008': 'Mandiri',
  '009': 'BNI',
  '011': 'Danamon',
  '013': 'Permata',
  '014': 'BCA',
  '016': 'Maybank',
  '022': 'CIMB Niaga',
  '028': 'OCBC',
  '200': 'BTN',
  '451': 'BSI',
}

export function bankName(code: string): string {
  return BANK_NAMES[code] ?? `Bank kode ${code}`
}

/** Gabungkan label dengan koma dan "dan": "a, b, dan c". */
export function joinIndonesian(items: readonly string[]): string {
  if (items.length <= 1) return items.join('')
  if (items.length === 2) return `${items[0] ?? ''} dan ${items[1] ?? ''}`
  return `${items.slice(0, -1).join(', ')}, dan ${items.at(-1) ?? ''}`
}

/** Tanggal hari ini `YYYY-MM-DD` di zona `timeZone` (bawaan WIB, sama dengan server). */
export function todayIso(timeZone: string = DEFAULT_TIME_ZONE, now: Date = new Date()): string {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(now)
  const get = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((part) => part.type === type)?.value ?? ''
  return `${get('year')}-${get('month')}-${get('day')}`
}

/** Ukuran file: `820 KB`, `2,4 MB` (bilangan bulat byte, tanpa float). */
export function formatFileSize(bytes: number): string {
  const KIB = 1024
  const MIB = 1024 * 1024
  if (bytes < KIB) return `${bytes} B`
  if (bytes < MIB) return `${Math.round(bytes / KIB)} KB`
  const tenths = Math.round((bytes * 10) / MIB)
  const whole = Math.floor(tenths / 10)
  const fraction = tenths % 10
  return fraction === 0 ? `${whole} MB` : `${whole},${fraction} MB`
}

/** Inisial untuk avatar tanpa foto: "Rizky Pratama" → "RP". */
export function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('')
}

const MONEY_PATTERN = /^\d{1,3}(\.\d{3})+$|^\d+$/

/**
 * Rupiah penuh dari isian ("12.500.000", "Rp12.500.000", atau "12500000") sebagai `bigint`, atau
 * `null` bila bukan bilangan bulat rupiah. Tidak pernah melewati float.
 */
export function parseRupiahInput(value: string): bigint | null {
  const trimmed = value.replace(/\s+/g, '').replace(/^Rp/i, '')
  if (!MONEY_PATTERN.test(trimmed)) return null
  return BigInt(trimmed.replaceAll('.', ''))
}

/** Nilai kosong di daftar detail. */
export const EMPTY_VALUE = '—'

/** `value` atau tanda kosong. */
export function orEmpty(value: string | null | undefined): string {
  return value === null || value === undefined || value === '' ? EMPTY_VALUE : value
}

/**
 * Buka unduhan dari URL presigned. Dipanggil setelah request selesai, jadi memakai tautan
 * sementara (bukan `window.open`, yang diblokir popup blocker setelah `await`).
 */
export function startDownload(url: string): void {
  const link = document.createElement('a')
  link.href = url
  link.rel = 'noopener'
  link.target = '_blank'
  document.body.append(link)
  link.click()
  link.remove()
}
