/**
 * Format tampilan Indonesia (docs/design/README.md#bahasa-dan-konten):
 * Rupiah `Rp12.500.000` (ringkas `Rp3,68 M`, `Rp412,3 jt`), tanggal `4 Des 2026`,
 * jam 24-jam `08:05` dengan zona `WIB/WITA/WIT` mengikuti cabang.
 *
 * Uang tidak pernah float (CLAUDE.md aturan 1): nominal diterima sebagai `bigint`, string
 * bilangan bulat (bentuk yang dikirim API untuk int64), atau `number` yang merupakan safe integer.
 * Semua hitungan memakai `bigint`.
 */

/** Rupiah penuh sebagai bilangan bulat. Number pecahan atau di luar safe integer ditolak. */
export type MoneyInput = bigint | string | number

const INTEGER_PATTERN = /^-?\d+$/

/** Ubah nominal ke `bigint`; melempar `RangeError` bila bukan bilangan bulat rupiah. */
export function toRupiahBigInt(value: MoneyInput): bigint {
  if (typeof value === 'bigint') return value
  if (typeof value === 'number') {
    if (!Number.isSafeInteger(value)) {
      throw new RangeError(`Nominal rupiah harus bilangan bulat aman, bukan ${String(value)}`)
    }
    return BigInt(value)
  }
  const trimmed = value.trim()
  if (!INTEGER_PATTERN.test(trimmed)) {
    throw new RangeError(`Nominal rupiah harus bilangan bulat, bukan "${value}"`)
  }
  return BigInt(trimmed)
}

/** Kelompokkan digit dengan titik: 12500000 → "12.500.000". */
function groupThousands(digits: string): string {
  return digits.replace(/\B(?=(\d{3})+(?!\d))/g, '.')
}

function abs(value: bigint): bigint {
  return value < 0n ? -value : value
}

/** `Rp12.500.000`; negatif `-Rp12.500.000`. */
export function formatRupiah(value: MoneyInput): string {
  const amount = toRupiahBigInt(value)
  const sign = amount < 0n ? '-' : ''
  return `${sign}Rp${groupThousands(abs(amount).toString())}`
}

interface CompactUnit {
  readonly size: bigint
  readonly suffix: string
  readonly decimals: number
}

// Satuan Indonesia: triliun (T), miliar (M), juta (jt). Desimal mengikuti contoh design system:
// `Rp3,68 M` (2 desimal), `Rp412,3 jt` (1 desimal).
const COMPACT_UNITS: readonly CompactUnit[] = [
  { size: 1_000_000_000_000n, suffix: 'T', decimals: 2 },
  { size: 1_000_000_000n, suffix: 'M', decimals: 2 },
  { size: 1_000_000n, suffix: 'jt', decimals: 1 },
]

/** Bagi lalu bulatkan setengah ke atas (menjauhi nol untuk nilai positif). */
function divideRoundHalfUp(numerator: bigint, denominator: bigint): bigint {
  return (numerator * 2n + denominator) / (denominator * 2n)
}

/**
 * Ringkas untuk kartu angka: `Rp3,68 M`, `Rp412,3 jt`. Di bawah 1 juta tampil penuh.
 * Nol di belakang koma dibuang (`Rp5 jt`, bukan `Rp5,0 jt`). Hanya untuk tampilan; jangan
 * dipakai untuk nilai yang dihitung ulang.
 */
export function formatRupiahCompact(value: MoneyInput): string {
  const amount = toRupiahBigInt(value)
  const magnitude = abs(amount)
  const sign = amount < 0n ? '-' : ''
  const index = COMPACT_UNITS.findIndex((unit) => magnitude >= unit.size)
  if (index === -1) return formatRupiah(amount)
  let unit = COMPACT_UNITS[index]
  let scaled = unit ? scaleTo(magnitude, unit) : 0n
  // Pembulatan bisa mencapai 1.000 satuan (999.950.000 → 1.000 jt); tampilkan di satuan berikutnya.
  const larger = COMPACT_UNITS[index - 1]
  if (unit && larger && scaled >= 1000n * 10n ** BigInt(unit.decimals)) {
    unit = larger
    scaled = scaleTo(magnitude, larger)
  }
  if (!unit) return formatRupiah(amount)
  const scale = 10n ** BigInt(unit.decimals)
  const whole = groupThousands((scaled / scale).toString())
  const fraction = (scaled % scale).toString().padStart(unit.decimals, '0').replace(/0+$/, '')
  return `${sign}Rp${fraction === '' ? whole : `${whole},${fraction}`} ${unit.suffix}`
}

function scaleTo(magnitude: bigint, unit: CompactUnit): bigint {
  return divideRoundHalfUp(magnitude * 10n ** BigInt(unit.decimals), unit.size)
}

const MONTHS_SHORT = [
  'Jan',
  'Feb',
  'Mar',
  'Apr',
  'Mei',
  'Jun',
  'Jul',
  'Agu',
  'Sep',
  'Okt',
  'Nov',
  'Des',
] as const

const MONTHS_LONG = [
  'Januari',
  'Februari',
  'Maret',
  'April',
  'Mei',
  'Juni',
  'Juli',
  'Agustus',
  'September',
  'Oktober',
  'November',
  'Desember',
] as const

/** Zona waktu bawaan bila cabang belum diketahui. */
export const DEFAULT_TIME_ZONE = 'Asia/Jakarta'

const DATE_ONLY_PATTERN = /^(\d{4})-(\d{2})-(\d{2})$/

interface CalendarDate {
  readonly year: number
  readonly month: number
  readonly day: number
}

/** Tanggal kalender di zona `timeZone`. String `YYYY-MM-DD` dibaca apa adanya (tanpa zona). */
function calendarDate(value: Date | string, timeZone: string): CalendarDate {
  if (typeof value === 'string') {
    const match = DATE_ONLY_PATTERN.exec(value)
    if (match) {
      return { year: Number(match[1]), month: Number(match[2]), day: Number(match[3]) }
    }
  }
  const date = toDate(value)
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone,
    year: 'numeric',
    month: 'numeric',
    day: 'numeric',
  }).formatToParts(date)
  const get = (type: Intl.DateTimeFormatPartTypes) =>
    Number(parts.find((part) => part.type === type)?.value)
  return { year: get('year'), month: get('month'), day: get('day') }
}

function toDate(value: Date | string): Date {
  const date = typeof value === 'string' ? new Date(value) : value
  if (Number.isNaN(date.getTime())) {
    throw new RangeError(`Tanggal tidak valid: ${String(value)}`)
  }
  return date
}

/**
 * `4 Des 2026`. Terima `Date`, waktu ISO 8601 (dibaca di `timeZone`), atau tanggal `YYYY-MM-DD`
 * (tanggal kalender, tidak digeser zona).
 */
export function formatDate(value: Date | string, timeZone: string = DEFAULT_TIME_ZONE): string {
  const { year, month, day } = calendarDate(value, timeZone)
  return `${day} ${MONTHS_SHORT[month - 1] ?? ''} ${year}`
}

const WEEKDAYS_SHORT = ['Min', 'Sen', 'Sel', 'Rab', 'Kam', 'Jum', 'Sab'] as const

const WEEKDAYS_LONG = ['Minggu', 'Senin', 'Selasa', 'Rabu', 'Kamis', 'Jumat', 'Sabtu'] as const

/** Hari dalam minggu (0 = Minggu) dari tanggal kalender, tanpa zona waktu. */
function weekdayOf({ year, month, day }: CalendarDate): number {
  return new Date(Date.UTC(year, month - 1, day)).getUTCDay()
}

/** `Jum, 25 Des 2026`: tanggal dengan nama hari singkat, mis. daftar hari libur. */
export function formatDateWithWeekday(
  value: Date | string,
  timeZone: string = DEFAULT_TIME_ZONE,
): string {
  const date = calendarDate(value, timeZone)
  return `${WEEKDAYS_SHORT[weekdayOf(date)] ?? ''}, ${formatDate(value, timeZone)}`
}

/** `Jumat, 25 Desember 2026`: bentuk panjang untuk konfirmasi dan pembaca layar. */
export function formatLongDate(value: Date | string, timeZone: string = DEFAULT_TIME_ZONE): string {
  const date = calendarDate(value, timeZone)
  return `${WEEKDAYS_LONG[weekdayOf(date)] ?? ''}, ${date.day} ${MONTHS_LONG[date.month - 1] ?? ''} ${date.year}`
}

/** `Desember 2026`, untuk periode payroll. */
export function formatMonthYear(
  value: Date | string,
  timeZone: string = DEFAULT_TIME_ZONE,
): string {
  const { year, month } = calendarDate(value, timeZone)
  return `${MONTHS_LONG[month - 1] ?? ''} ${year}`
}

/** Jam 24-jam `08:05` di zona `timeZone` (Intl id-ID memakai titik, jadi disusun sendiri). */
export function formatTime(value: Date | string, timeZone: string = DEFAULT_TIME_ZONE): string {
  const parts = new Intl.DateTimeFormat('en-GB', {
    timeZone,
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23',
  }).formatToParts(toDate(value))
  const hour = parts.find((part) => part.type === 'hour')?.value ?? '00'
  const minute = parts.find((part) => part.type === 'minute')?.value ?? '00'
  return `${hour}:${minute}`
}

// Zona waktu Indonesia (IANA) → singkatan resmi. Pontianak memakai WIB.
const ZONE_ABBREVIATIONS: Readonly<Record<string, string>> = {
  'Asia/Jakarta': 'WIB',
  'Asia/Pontianak': 'WIB',
  'Asia/Makassar': 'WITA',
  'Asia/Jayapura': 'WIT',
}

/** `WIB`, `WITA`, `WIT`; zona di luar Indonesia tampil sebagai offset (`GMT+8`). */
export function timeZoneAbbreviation(timeZone: string, at: Date = new Date()): string {
  const known = ZONE_ABBREVIATIONS[timeZone]
  if (known) return known
  const offset = new Intl.DateTimeFormat('en-US', { timeZone, timeZoneName: 'shortOffset' })
    .formatToParts(at)
    .find((part) => part.type === 'timeZoneName')?.value
  return offset ?? timeZone
}

/** `08:05 WITA`: jam di zona cabang beserta singkatannya. */
export function formatTimeWithZone(
  value: Date | string,
  timeZone: string = DEFAULT_TIME_ZONE,
): string {
  return `${formatTime(value, timeZone)} ${timeZoneAbbreviation(timeZone, toDate(value))}`
}

/** `4 Des 2026 08:05 WIB`. */
export function formatDateTime(value: Date | string, timeZone: string = DEFAULT_TIME_ZONE): string {
  return `${formatDate(value, timeZone)} ${formatTimeWithZone(value, timeZone)}`
}

/** Bilangan bulat dengan pemisah ribuan titik: `1.240`. */
export function formatNumber(value: number | bigint): string {
  if (typeof value === 'number' && !Number.isInteger(value)) {
    throw new RangeError('formatNumber hanya untuk bilangan bulat')
  }
  const text = (typeof value === 'bigint' ? abs(value) : Math.abs(value)).toString()
  const negative = typeof value === 'bigint' ? value < 0n : value < 0
  return `${negative ? '-' : ''}${groupThousands(text)}`
}
