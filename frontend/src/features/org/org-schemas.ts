/**
 * Skema Zod form Organisasi. Pesan menyebut apa yang salah dan cara memperbaikinya
 * (docs/design/README.md#bahasa-dan-konten). Pesan umum (wajib diisi, terlalu panjang) dari
 * `lib/zod-id.ts`.
 */
import { z } from 'zod'

import { percentInputToRate } from './org-format'

/** Teks wajib, dipangkas. */
export const requiredText = (label: string, max: number) =>
  z.string().trim().min(1, `Isi ${label}.`).max(max)

/** Teks opsional; kosong dikirim sebagai `null`. */
export const optionalText = (max: number) =>
  z
    .string()
    .trim()
    .max(max)
    .transform((value) => (value === '' ? null : value))

/** Nomor opsional berupa angka saja (nomor BPJS). */
const optionalDigits = (label: string, max: number) =>
  z
    .string()
    .trim()
    .refine((value) => /^\d*$/.test(value), { error: `${label} hanya boleh berisi angka.` })
    .refine((value) => value.length <= max, { error: `${label} maksimal ${max} digit.` })
    .transform((value) => (value === '' ? null : value))

const PERCENT = /^\d([.,]\d{1,2})?$/

const jkkPercent = z
  .string()
  .trim()
  .min(1, 'Isi tarif JKK.')
  .refine((value) => PERCENT.test(value), {
    error:
      'Tulis tarif dalam persen di bawah 10%, paling banyak 2 angka di belakang koma, contoh: 0,24.',
  })
  .refine((value) => !/^0+([.,]0+)?$/.test(value), { error: 'Tarif JKK harus lebih dari 0%.' })
  .transform(percentInputToRate)

const entityBase = {
  legal_name: requiredText('nama legal entitas', 200),
  bpjs_tk_number: optionalDigits('Nomor BPJS Ketenagakerjaan', 20),
  bpjs_kes_number: optionalDigits('Nomor BPJS Kesehatan', 20),
  address: optionalText(500),
  jkk_risk_rate: jkkPercent,
}

const npwpDigits = (value: string) => value.replace(/\s+/g, '').length

/** NPWP 16 digit; kosong = `undefined` (tidak dikirim). Spasi dibuang. */
const optionalNpwp = z
  .string()
  .trim()
  .refine((value) => /^[\d\s]*$/.test(value), {
    error: 'NPWP hanya boleh berisi angka.',
    abort: true,
  })
  .refine((value) => value === '' || npwpDigits(value) === 16, {
    error: (issue) => `NPWP harus 16 digit (sekarang ${npwpDigits(String(issue.input))} digit).`,
  })
  .transform((value) => (value === '' ? undefined : value.replace(/\s+/g, '')))

/**
 * Entitas. NPWP 16 digit wajib saat menambah; saat mengubah, kosong = tidak diubah (nilai lama
 * tidak pernah dikirim ke browser, hanya versi ter-mask).
 */
export const entitySchema = (isNew: boolean) =>
  z
    .object({
      ...entityBase,
      npwp: optionalNpwp,
    })
    .refine((value) => !isNew || value.npwp !== undefined, {
      path: ['npwp'],
      error: 'Isi NPWP.',
    })

/** Derajat desimal opsional; koma atau titik desimal. Kosong = `null`. */
const coordinate = (label: string, min: number, max: number, example: string) =>
  z
    .string()
    .trim()
    .refine((value) => value === '' || /^-?\d+([.,]\d+)?$/.test(value), {
      error: `${label} harus berupa angka desimal, contoh: ${example}.`,
    })
    .transform((value) => (value === '' ? null : Number(value.replace(',', '.'))))
    .refine((value) => value === null || (value >= min && value <= max), {
      error: `${label} harus di antara ${min} dan ${max}.`,
    })

export const TIME_ZONE_VALUES = ['Asia/Jakarta', 'Asia/Makassar', 'Asia/Jayapura'] as const

export const branchSchema = z
  .object({
    entity_id: z.string().min(1, 'Pilih entitas.'),
    name: requiredText('nama cabang', 120),
    address: optionalText(500),
    time_zone: z.enum(TIME_ZONE_VALUES, { error: 'Pilih zona waktu cabang.' }),
    latitude: coordinate('Latitude', -90, 90, '-6,2088'),
    longitude: coordinate('Longitude', -180, 180, '106,8456'),
    geofence_radius_m: z
      .string()
      .trim()
      .min(1, 'Isi radius geofence.')
      .refine((value) => /^\d+$/.test(value), { error: 'Radius ditulis dalam meter tanpa koma.' })
      .transform(Number)
      .refine((value) => value >= 10 && value <= 5000, {
        error: 'Radius geofence harus 10 sampai 5.000 meter.',
      }),
    min_wage_region_code: z.string().transform((value) => (value === '' ? null : value)),
  })
  // Server mengubah atau mengosongkan titik geofence berdua.
  .refine((value) => value.latitude !== null || value.longitude === null, {
    path: ['latitude'],
    error: 'Isi latitude juga, atau kosongkan keduanya.',
  })
  .refine((value) => value.longitude !== null || value.latitude === null, {
    path: ['longitude'],
    error: 'Isi longitude juga, atau kosongkan keduanya.',
  })

export const departmentSchema = z.object({
  name: requiredText('nama departemen', 120),
  parent_id: z.string().transform((value) => (value === '' ? null : value)),
  cost_center: optionalText(50),
})

export const positionSchema = z.object({
  name: requiredText('nama jabatan', 120),
  department_id: z.string().transform((value) => (value === '' ? null : value)),
})

/** Rupiah penuh opsional; titik ribuan boleh ditulis. Maksimal 15 digit (aman sebagai number). */
const optionalRupiah = (label: string) =>
  z
    .string()
    .trim()
    .transform((value) => value.replaceAll('.', ''))
    .refine((value) => /^\d*$/.test(value), {
      error: `${label} ditulis dalam rupiah tanpa koma, contoh: 6.000.000.`,
    })
    .refine((value) => value.length <= 15, { error: `${label} terlalu besar.` })
    .transform((value) => (value === '' ? null : Number(value)))

export const gradeSchema = z
  .object({
    name: requiredText('nama grade', 60),
    salary_min: optionalRupiah('Gaji minimum'),
    salary_max: optionalRupiah('Gaji maksimum'),
  })
  .refine(
    (value) =>
      value.salary_min === null ||
      value.salary_max === null ||
      value.salary_max >= value.salary_min,
    {
      path: ['salary_max'],
      error: 'Gaji maksimum tidak boleh lebih kecil dari gaji minimum.',
    },
  )

export const tenantSchema = z.object({
  name: requiredText('nama tampilan perusahaan', 200),
  timezone_default: z.enum(TIME_ZONE_VALUES, { error: 'Pilih zona waktu bawaan.' }),
})
