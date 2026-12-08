/**
 * Skema Zod form S02: jadwal kerja, kebijakan kehadiran cabang, dan titik geofence. Pesan menyebut
 * apa yang salah dan cara memperbaikinya.
 */
import { z } from 'zod'

import { requiredText } from '@/features/org/org-schemas'

import { isWeekday, minutesOfDay, parseTime, type Weekday } from './schedule-format'

/** Batas yang sama dengan kontrak `WorkScheduleInput`. */
export const SCHEDULE_LIMITS = {
  nameMax: 80,
  breakMax: 240,
  toleranceMax: 120,
} as const

/** Radius geofence cabang (kontrak `Branch.geofence_radius_m`, sama dengan form Organisasi). */
export const RADIUS_MIN = 10
export const RADIUS_MAX = 5000
export const RADIUS_DEFAULT = 100

const time = (label: string) =>
  z
    .string()
    .trim()
    .min(1, `Isi ${label}.`)
    .transform((value, ctx) => {
      const parsed = parseTime(value)
      if (parsed === null) {
        ctx.addIssue({
          code: 'custom',
          message: `Tulis ${label} dalam format 24 jam, contoh: 08:00 atau 17:30.`,
        })
        return z.NEVER
      }
      return parsed
    })

const minutes = (label: string, max: number) =>
  z
    .string()
    .trim()
    .min(1, `Isi ${label}. Tulis 0 bila tidak ada.`)
    .refine((value) => /^\d+$/.test(value), {
      error: `${label} ditulis dalam menit, angka bulat tanpa koma.`,
      abort: true,
    })
    .transform(Number)
    .refine((value) => value <= max, { error: `${label} paling lama ${max} menit.` })

export const scheduleSchema = z
  .object({
    name: requiredText('nama jadwal', SCHEDULE_LIMITS.nameMax),
    days_of_week: z
      .array(z.number())
      .transform((days) =>
        [...new Set(days)].filter((day): day is Weekday => isWeekday(day)).sort((a, b) => a - b),
      )
      .refine((days) => days.length > 0, { error: 'Pilih minimal satu hari kerja.' }),
    start_time: time('jam masuk'),
    end_time: time('jam pulang'),
    break_minutes: minutes('Istirahat', SCHEDULE_LIMITS.breakMax),
    late_tolerance_min: minutes('Toleransi telat', SCHEDULE_LIMITS.toleranceMax),
  })
  .superRefine((value, ctx) => {
    const span = minutesOfDay(value.end_time) - minutesOfDay(value.start_time)
    if (span <= 0) {
      ctx.addIssue({
        code: 'custom',
        path: ['end_time'],
        message: 'Jam pulang harus setelah jam masuk di hari yang sama.',
      })
      return
    }
    if (value.break_minutes >= span) {
      ctx.addIssue({
        code: 'custom',
        path: ['break_minutes'],
        message: `Istirahat harus lebih singkat dari jam kerja (${span} menit).`,
      })
    }
  })

export type ScheduleFormInput = z.input<typeof scheduleSchema>
export type ScheduleFormOutput = z.output<typeof scheduleSchema>

/** Derajat desimal; koma atau titik desimal. Kosong = `null`. */
const coordinate = (label: string, min: number, max: number, example: string) =>
  z
    .string()
    .trim()
    .refine((value) => value === '' || /^-?\d+([.,]\d+)?$/.test(value), {
      error: `${label} harus berupa angka desimal, contoh: ${example}.`,
      abort: true,
    })
    .transform((value) => (value === '' ? null : Number(value.replace(',', '.'))))
    .refine((value) => value === null || (value >= min && value <= max), {
      error: `${label} harus di antara ${min} dan ${max}.`,
    })

const radius = z
  .string()
  .trim()
  .min(1, 'Isi radius geofence.')
  .refine((value) => /^\d+$/.test(value.replaceAll('.', '')), {
    error: 'Radius ditulis dalam meter, angka bulat tanpa koma.',
    abort: true,
  })
  .transform((value) => Number(value.replaceAll('.', '')))
  .refine((value) => value >= RADIUS_MIN && value <= RADIUS_MAX, {
    error: `Radius geofence harus ${RADIUS_MIN} sampai 5.000 meter.`,
  })

/**
 * Kebijakan kehadiran + titik geofence cabang dalam satu panel. Wajib geofence butuh titik lokasi:
 * tanpa titik, semua clock-in cabang itu akan ditolak.
 */
export const branchAttendanceSchema = z
  .object({
    schedule_id: z.string().min(1, 'Pilih jadwal kerja cabang.'),
    require_face: z.boolean(),
    require_geofence: z.boolean(),
    allow_outside_with_reason: z.boolean(),
    latitude: coordinate('Latitude', -90, 90, '-6,2088'),
    longitude: coordinate('Longitude', -180, 180, '106,8456'),
    geofence_radius_m: radius,
  })
  .superRefine((value, ctx) => {
    if (value.latitude === null && value.longitude !== null) {
      ctx.addIssue({
        code: 'custom',
        path: ['latitude'],
        message: 'Isi latitude juga, atau kosongkan keduanya.',
      })
    }
    if (value.longitude === null && value.latitude !== null) {
      ctx.addIssue({
        code: 'custom',
        path: ['longitude'],
        message: 'Isi longitude juga, atau kosongkan keduanya.',
      })
    }
    if (value.require_geofence && value.latitude === null && value.longitude === null) {
      ctx.addIssue({
        code: 'custom',
        path: ['require_geofence'],
        message:
          'Wajib geofence butuh titik lokasi cabang. Tentukan titik di peta atau isi latitude dan longitude, atau matikan wajib geofence.',
      })
    }
  })
  // Di luar geofence hanya berarti bila geofence diwajibkan.
  .transform((value) => ({
    ...value,
    allow_outside_with_reason: value.require_geofence && value.allow_outside_with_reason,
  }))

export type BranchAttendanceInput = z.input<typeof branchAttendanceSchema>
export type BranchAttendanceOutput = z.output<typeof branchAttendanceSchema>

/** Angka desimal untuk field koordinat: koma Indonesia, paling banyak 6 angka di belakang koma. */
export function coordinateInput(value: number | null): string {
  if (value === null) return ''
  return String(Number(value.toFixed(6))).replace('.', ',')
}

/** Nilai field koordinat yang sudah sah sebagai angka, atau `null` (kosong/salah). */
export function parseCoordinate(value: string, min: number, max: number): number | null {
  const text = value.trim()
  if (!/^-?\d+([.,]\d+)?$/.test(text)) return null
  const number = Number(text.replace(',', '.'))
  return number >= min && number <= max ? number : null
}

/** Radius yang sudah sah, atau `null`. */
export function parseRadius(value: string): number | null {
  const text = value.trim().replaceAll('.', '')
  if (!/^\d+$/.test(text)) return null
  const number = Number(text)
  return number >= RADIUS_MIN && number <= RADIUS_MAX ? number : null
}

/**
 * Libur perusahaan: tanggal dalam tahun yang dibuka, nama, entitas. Libur untuk semua entitas
 * (entitas kosong) hanya boleh dibuat Super Admin; peran lain wajib memilih entitas.
 */
export const companyHolidaySchema = (year: number, allowAllEntities: boolean) =>
  z.object({
    date: z
      .string()
      .min(1, 'Isi tanggal libur.')
      .refine((value) => /^\d{4}-\d{2}-\d{2}$/.test(value), {
        error: 'Tanggal tidak lengkap. Pilih tanggal dari kalender atau ketik lengkap.',
        abort: true,
      })
      .refine((value) => value.startsWith(`${year}-`), {
        error: `Pilih tanggal di tahun ${year}. Untuk tahun lain, ganti tahun di atas daftar.`,
      }),
    name: requiredText('nama hari libur', 120),
    entity_id: z
      .string()
      .refine((value) => allowAllEntities || value !== '', { error: 'Pilih entitas.' })
      .transform((value) => (value === '' ? null : value)),
  })

export type CompanyHolidayInput = z.input<ReturnType<typeof companyHolidaySchema>>
export type CompanyHolidayOutput = z.output<ReturnType<typeof companyHolidaySchema>>
