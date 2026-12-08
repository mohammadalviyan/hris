/**
 * Tampilan dan parsing jadwal kerja (S02): hari kerja, jam 24 jam, ringkasan satu baris seperti
 * "Sen–Jum, 08:00–17:00, istirahat 60 menit".
 *
 * Hari kerja memakai nomor ISO 8601: 1 = Senin … 7 = Minggu.
 */

export type Weekday = 1 | 2 | 3 | 4 | 5 | 6 | 7

export const WEEKDAYS: readonly {
  readonly value: Weekday
  readonly short: string
  readonly long: string
}[] = [
  { value: 1, short: 'Sen', long: 'Senin' },
  { value: 2, short: 'Sel', long: 'Selasa' },
  { value: 3, short: 'Rab', long: 'Rabu' },
  { value: 4, short: 'Kam', long: 'Kamis' },
  { value: 5, short: 'Jum', long: 'Jumat' },
  { value: 6, short: 'Sab', long: 'Sabtu' },
  { value: 7, short: 'Min', long: 'Minggu' },
]

const SHORT = new Map(WEEKDAYS.map((day) => [day.value, day.short]))

export function isWeekday(value: number): value is Weekday {
  return Number.isInteger(value) && value >= 1 && value <= 7
}

/**
 * Hari kerja ringkas: tiga hari berurutan atau lebih jadi rentang ("Sen–Jum"), selain itu
 * dipisah koma ("Sen, Rab, Jum"). Tujuh hari = "Setiap hari".
 */
export function formatWorkdays(days: readonly number[]): string {
  const sorted = [...new Set(days)].filter(isWeekday).sort((a, b) => a - b)
  if (sorted.length === 0) return 'Tanpa hari kerja'
  if (sorted.length === 7) return 'Setiap hari'
  const runs: Weekday[][] = []
  for (const day of sorted) {
    const run = runs.at(-1)
    if (run?.at(-1) === day - 1) run.push(day)
    else runs.push([day])
  }
  return runs
    .flatMap((run) => {
      const first = run[0]
      const last = run.at(-1)
      if (first === undefined || last === undefined) return []
      if (run.length >= 3) return [`${SHORT.get(first) ?? ''}–${SHORT.get(last) ?? ''}`]
      return run.map((day) => SHORT.get(day) ?? '')
    })
    .join(', ')
}

const TIME = /^([01]\d|2[0-3]):([0-5]\d)$/

/** Jam `HH:MM` yang sah (00:00–23:59). */
export function isTime(value: string): boolean {
  return TIME.test(value)
}

/**
 * Jam yang diketik dengan toleran jadi `HH:MM`: "8", "8:00", "08.00", "0800", "8 00" →
 * "08:00". Bukan jam yang sah → `null`.
 */
export function parseTime(input: string): string | null {
  const text = input.trim()
  let hour: string | undefined
  let minute: string | undefined
  const separated = /^(\d{1,2})[:.\s](\d{2})$/.exec(text)
  const compact = /^(\d{1,2})(\d{2})?$/.exec(text)
  if (separated) {
    hour = separated[1]
    minute = separated[2]
  } else if (compact) {
    // "8" / "08" = jam saja; "800" / "0800" = jam + menit.
    hour = compact[1]
    minute = compact[2] ?? '00'
  }
  if (hour === undefined || minute === undefined) return null
  const value = `${hour.padStart(2, '0')}:${minute}`
  return isTime(value) ? value : null
}

/** Menit sejak tengah malam dari `HH:MM` (sudah sah). */
export function minutesOfDay(time: string): number {
  const [hour = '0', minute = '0'] = time.split(':')
  return Number(hour) * 60 + Number(minute)
}

/** `HH:MM:SS` dari server ditampilkan `HH:MM`. */
export function displayTime(time: string): string {
  return time.slice(0, 5)
}

export interface ScheduleSummaryInput {
  readonly days_of_week: readonly number[]
  readonly start_time: string
  readonly end_time: string
  readonly break_minutes: number
}

/** "Sen–Jum, 08:00–17:00, istirahat 60 menit" (tanpa istirahat: "tanpa istirahat"). */
export function formatScheduleSummary(schedule: ScheduleSummaryInput): string {
  const hours = `${displayTime(schedule.start_time)}–${displayTime(schedule.end_time)}`
  const rest =
    schedule.break_minutes > 0 ? `istirahat ${schedule.break_minutes} menit` : 'tanpa istirahat'
  return `${formatWorkdays(schedule.days_of_week)}, ${hours}, ${rest}`
}

/** "15 menit"; 0 = "Tanpa toleransi". */
export function formatTolerance(minutes: number): string {
  return minutes > 0 ? `${minutes} menit` : 'Tanpa toleransi'
}
