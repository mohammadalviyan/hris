/**
 * Pesan validasi Zod dalam Bahasa Indonesia untuk pengguna (bukan pesan teknis locale bawaan).
 * Dipasang oleh `useAppForm` (dan setup test), jadi Zod tidak ikut di chunk utama. Skema tetap
 * boleh memberi pesan sendiri yang lebih spesifik; pesan di skema selalu menang atas peta ini.
 */
import { z } from 'zod'

const customError: z.core.$ZodErrorMap = (issue) => {
  switch (issue.code) {
    case 'invalid_type':
      return issue.input === undefined || issue.input === null || issue.input === ''
        ? 'Wajib diisi.'
        : 'Isian belum benar.'
    case 'too_small': {
      const minimum = Number(issue.minimum)
      if (issue.origin === 'string') {
        return minimum <= 1 ? 'Wajib diisi.' : `Minimal ${minimum} karakter.`
      }
      if (issue.origin === 'array' || issue.origin === 'set') {
        return minimum <= 1 ? 'Pilih minimal satu.' : `Pilih minimal ${minimum}.`
      }
      return `Minimal ${String(issue.minimum)}.`
    }
    case 'too_big':
      if (issue.origin === 'string') return `Maksimal ${String(issue.maximum)} karakter.`
      if (issue.origin === 'array' || issue.origin === 'set') {
        return `Pilih maksimal ${String(issue.maximum)}.`
      }
      return `Maksimal ${String(issue.maximum)}.`
    case 'invalid_format':
      if (issue.format === 'email') {
        return 'Format email belum benar, contoh: nama@perusahaan.co.id.'
      }
      return 'Format belum benar.'
    case 'invalid_value':
      return 'Pilih salah satu pilihan yang tersedia.'
    default:
      return 'Isian belum benar.'
  }
}

let configured = false

/** Pasang peta pesan Indonesia sekali; aman dipanggil berulang. */
export function configureZodIndonesian(): void {
  if (configured) return
  z.config({ customError })
  configured = true
}

/** Jumlah digit (tanpa spasi) dengan pesan yang menyebut jumlah sekarang. */
function digitCount(value: string): number {
  return value.replace(/\s+/g, '').length
}

/**
 * Field angka dengan panjang tetap, mis. NIK atau NPWP 16 digit:
 * "NIK harus 16 digit (sekarang 15 digit)". Spasi dibuang sebelum disimpan.
 */
export function fixedDigits(label: string, length: number) {
  return z
    .string()
    .trim()
    .min(1, `Isi ${label}.`)
    .refine((value) => /^[\d\s]+$/.test(value), { error: `${label} hanya boleh berisi angka.` })
    .refine((value) => digitCount(value) === length, {
      error: (issue) =>
        `${label} harus ${length} digit (sekarang ${digitCount(String(issue.input))} digit).`,
    })
    .transform((value) => value.replace(/\s+/g, ''))
}
