/**
 * Menerjemahkan error API auth menjadi keadaan yang ditampilkan halaman A01/A02.
 * Satu-satunya tempat yang membaca `type`, status, dan extension problem untuk auth.
 */
import { ApiError, type FieldError } from '@/api/client'

export type AuthFailure =
  | { kind: 'invalid_credentials' }
  | { kind: 'locked'; until: Date | undefined }
  | { kind: 'invalid_code' }
  | { kind: 'session_expired' }
  | { kind: 'invalid_token' }
  | { kind: 'validation'; fieldErrors: readonly FieldError[] }
  | { kind: 'network' }
  | { kind: 'server'; requestId: string | undefined }

/** Kegagalan yang sama di semua form auth: jaringan, server, sesi login berakhir. */
export type GeneralFailure = Extract<
  AuthFailure,
  { kind: 'network' | 'server' | 'session_expired' }
>

export function isGeneralFailure(failure: AuthFailure): failure is GeneralFailure {
  return (
    failure.kind === 'network' || failure.kind === 'server' || failure.kind === 'session_expired'
  )
}

export type AuthStep = 'login' | 'second_factor' | 'reset' | 'other'

function problemExtension(error: ApiError, key: string): unknown {
  const problem: Record<string, unknown> | undefined = error.problem
  return problem?.[key]
}

/** `locked_until` (RFC 3339) dari `AccountLockedProblem`. */
function lockedUntil(error: ApiError): Date | undefined {
  const value = problemExtension(error, 'locked_until')
  if (typeof value !== 'string') return undefined
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? undefined : date
}

/** 423 `urn:hris:problem:account-locked`: 5 kali gagal berturut-turut, terkunci 15 menit. */
function isLocked(error: ApiError): boolean {
  return error.status === 423 || error.problem?.type === 'urn:hris:problem:account-locked'
}

export function classifyAuthError(error: unknown, step: AuthStep): AuthFailure {
  if (!(error instanceof ApiError)) {
    // fetch gagal (offline, DNS, timeout) atau respons tidak sesuai bentuk yang diharapkan.
    return error instanceof TypeError ||
      (error instanceof DOMException && error.name === 'TimeoutError')
      ? { kind: 'network' }
      : { kind: 'server', requestId: undefined }
  }
  if (isLocked(error)) {
    return { kind: 'locked', until: lockedUntil(error) }
  }
  switch (step) {
    case 'login':
      // 401 `invalid-credentials`: pesan tidak menyebut email atau password yang salah.
      if (error.status === 401) return { kind: 'invalid_credentials' }
      break
    case 'second_factor':
      // Kode salah = 422 pada field `code`/`recovery_code`. 401 = sesi menunggu 2FA berakhir
      // (15 menit); 409 = sesi tidak sedang menunggu langkah ini. Keduanya: masuk ulang.
      if (error.status === 401 || error.status === 409) return { kind: 'session_expired' }
      if (error.status === 422) return { kind: 'invalid_code' }
      break
    case 'reset':
      // Token tidak dikenal, kedaluwarsa, atau sudah dipakai = 422 field `token`.
      if (
        error.status === 422 &&
        error.fieldErrors.some((fieldError) => fieldError.field === 'token')
      ) {
        return { kind: 'invalid_token' }
      }
      break
    case 'other':
      if (error.status === 401) return { kind: 'session_expired' }
      break
  }
  if (error.status === 422 && error.fieldErrors.length > 0) {
    return { kind: 'validation', fieldErrors: error.fieldErrors }
  }
  return { kind: 'server', requestId: error.problem?.request_id }
}

const HOUR_MINUTE: Intl.DateTimeFormatOptions = {
  hour: '2-digit',
  minute: '2-digit',
  hourCycle: 'h23',
}

/** Singkatan zona waktu Indonesia dari offset menit (WIB +7, WITA +8, WIT +9). */
function indonesianZone(date: Date): string | undefined {
  const offsetHours = -date.getTimezoneOffset() / 60
  return { 7: 'WIB', 8: 'WITA', 9: 'WIT' }[offsetHours]
}

/** Jam 24-jam dengan titik dua, mis. `10:42 WIB` (docs/design/README.md, bagian Format). */
export function formatClock(date: Date): string {
  const parts = new Intl.DateTimeFormat('id-ID', HOUR_MINUTE).formatToParts(date)
  const hour = parts.find((part) => part.type === 'hour')?.value ?? ''
  const minute = parts.find((part) => part.type === 'minute')?.value ?? ''
  const zone = indonesianZone(date)
  return zone ? `${hour}:${minute} ${zone}` : `${hour}:${minute}`
}
