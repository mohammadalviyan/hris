/**
 * Endpoint auth (`backend/api/openapi.yaml`, tag `auth`; layar A01, A02) lewat client bertipe
 * `api`. Halaman auth memanggil fungsi di file ini, bukan `api` langsung, agar pemetaan respons
 * dan error ada di satu tempat.
 */
import { api, ApiError, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'

type Schemas = components['schemas']

export type LoginNext = Schemas['AuthNext']
export type LoginInput = Schemas['LoginRequest']
export type Me = Schemas['Me']
export type AuthTenant = Schemas['AuthTenant']

export type SecondFactorInput = { kind: 'totp'; code: string } | { kind: 'recovery'; code: string }

export interface TotpSetup {
  /** Kunci teks base32 untuk dimasukkan manual ke aplikasi authenticator. */
  secret: string
  /** QR dari URI `otpauth://` sebagai data URI PNG. */
  qrImageSrc: string
}

export interface ResetPasswordInput {
  token: string
  password: string
}

/** Perusahaan dari subdomain, untuk halaman Masuk. Subdomain tidak dikenal → `ApiError` 404. */
export function getTenant(signal?: AbortSignal): Promise<AuthTenant> {
  return unwrap(api.GET('/api/v1/auth/tenant', signal ? { signal } : {}))
}

export async function login(input: LoginInput): Promise<LoginNext> {
  const result = await unwrap(api.POST('/api/v1/auth/login', { body: input }))
  return result.next
}

/** Berhasil = 204: sesi menjadi penuh. */
export async function verifySecondFactor(input: SecondFactorInput): Promise<void> {
  const body = input.kind === 'totp' ? { code: input.code } : { recovery_code: input.code }
  await unwrap(api.POST('/api/v1/auth/2fa/verify', { body }))
}

/** Selalu 204 di server, juga bila sesi sudah berakhir. */
export async function logout(): Promise<void> {
  await unwrap(api.POST('/api/v1/auth/logout'))
}

/**
 * Pengguna yang sedang masuk, atau `null` bila belum login. Sesi yang masih menunggu 2FA juga
 * dijawab 401 (`mfa-required`) dan dianggap belum login: pengguna mengulang dari halaman Masuk.
 */
export async function getCurrentUser(signal?: AbortSignal): Promise<Me | null> {
  try {
    return await unwrap(api.GET('/api/v1/auth/me', signal ? { signal } : {}))
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return null
    }
    throw error
  }
}

export async function startTotpSetup(): Promise<TotpSetup> {
  const setup = await unwrap(api.POST('/api/v1/auth/2fa/setup'))
  return { secret: setup.secret, qrImageSrc: setup.qr_code }
}

/** Mengaktifkan 2FA; mengembalikan 10 kode pemulihan yang hanya tampil sekali. */
export async function enableTotp(code: string): Promise<readonly string[]> {
  const result = await unwrap(api.POST('/api/v1/auth/2fa/enable', { body: { code } }))
  return result.recovery_codes
}

/** Selalu 202 tanpa body, email terdaftar atau tidak. */
export async function requestPasswordReset(email: string): Promise<void> {
  await unwrap(api.POST('/api/v1/auth/password/forgot', { body: { email } }))
}

/** Token dari tautan atur ulang password atau tautan undangan. */
export async function resetPassword(input: ResetPasswordInput): Promise<void> {
  await unwrap(api.POST('/api/v1/auth/password/reset', { body: input }))
}
