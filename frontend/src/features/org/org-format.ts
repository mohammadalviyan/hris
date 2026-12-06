/**
 * Konversi dan format nilai Organisasi tanpa hitungan float: tarif JKK disimpan API sebagai
 * pecahan desimal dalam string (`"0.0024"`) dan diisi pengguna sebagai persen (`0,24`).
 */
import type { TimeZone } from './org-api'

const DECIMAL = /^(\d+)(?:[.,](\d+))?$/

function trimNumber(integer: string, fraction: string, separator: string): string {
  const int = integer.replace(/^0+(?=\d)/, '')
  const frac = fraction.replace(/0+$/, '')
  return frac === '' ? int : `${int}${separator}${frac}`
}

/** Geser koma desimal: `shift` positif ke kanan (×10ⁿ), negatif ke kiri. */
function shiftDecimal(value: string, shift: number, separator: string): string {
  const match = DECIMAL.exec(value.trim())
  if (!match) throw new RangeError(`Bukan angka desimal: "${value}"`)
  let integer = match[1] ?? '0'
  let fraction = match[2] ?? ''
  if (shift > 0) {
    fraction = fraction.padEnd(shift, '0')
    integer += fraction.slice(0, shift)
    fraction = fraction.slice(shift)
  } else {
    integer = integer.padStart(-shift + 1, '0')
    fraction = integer.slice(integer.length + shift) + fraction
    integer = integer.slice(0, integer.length + shift)
  }
  return trimNumber(integer, fraction, separator)
}

/** `"0.0024"` → `"0,24"` (persen, koma desimal Indonesia). */
export function rateToPercentInput(rate: string): string {
  return shiftDecimal(rate, 2, ',')
}

/** `"0,24"` atau `"0.24"` → `"0.0024"` (pecahan untuk API). */
export function percentInputToRate(percent: string): string {
  return shiftDecimal(percent, -2, '.')
}

/** `"0.0024"` → `"0,24%"`. */
export function formatRate(rate: string): string {
  return `${rateToPercentInput(rate)}%`
}

export const TIME_ZONES: readonly { readonly value: TimeZone; readonly label: string }[] = [
  { value: 'Asia/Jakarta', label: 'WIB (Asia/Jakarta)' },
  { value: 'Asia/Makassar', label: 'WITA (Asia/Makassar)' },
  { value: 'Asia/Jayapura', label: 'WIT (Asia/Jayapura)' },
]

const TIME_ZONE_SHORT: Readonly<Record<TimeZone, string>> = {
  'Asia/Jakarta': 'WIB',
  'Asia/Makassar': 'WITA',
  'Asia/Jayapura': 'WIT',
}

export function formatTimeZone(zone: TimeZone): string {
  return TIME_ZONE_SHORT[zone]
}

const coordinate = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 6 })

/** `-6.2088, 106.8456` → `-6,2088; 106,8456` (titik koma memisahkan karena koma = desimal). */
export function formatCoordinates(latitude: number, longitude: number): string {
  return `${coordinate.format(latitude)}; ${coordinate.format(longitude)}`
}

const meters = new Intl.NumberFormat('id-ID', { maximumFractionDigits: 0 })

export function formatMeters(value: number): string {
  return `${meters.format(value)} m`
}
