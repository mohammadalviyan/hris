/**
 * Adapter endpoint auth (`docs/04-api.md`, bagian "Auth & sesi").
 *
 * Halaman auth hanya memanggil fungsi di file ini dan memakai tipe domain di bawah. Selama
 * kontrak auth belum ada di `backend/api/openapi.yaml`, request dikirim lewat `api` tanpa tipe
 * path (tetap memakai middleware CSRF, timeout, dan cookie yang sama) dan respons divalidasi
 * dengan Zod. Setelah `schema.gen.ts` memuat path auth, ganti isi setiap fungsi dengan
 * `unwrap(api.POST('/api/v1/auth/...', ...))` dan petakan tipe hasil generate ke tipe domain.
 * Bagian yang bergantung pada kontrak ditandai `KONTRAK:`.
 */
import { z } from 'zod'

import { api, ApiError, isProblem } from '@/api/client'

export type LoginNext = 'done' | 'mfa_verify' | 'mfa_setup'

export interface LoginInput {
  email: string
  password: string
  remember: boolean
}

export type SecondFactorInput = { kind: 'totp'; code: string } | { kind: 'recovery'; code: string }

export interface CurrentUser {
  id: string
  email: string
  name: string
  roles: readonly string[]
}

export interface TotpSetup {
  /** Kunci rahasia TOTP untuk dimasukkan manual ke aplikasi authenticator. */
  secret: string
  /** Gambar QR (data URL atau URL) yang memuat URI `otpauth://`. */
  qrImageSrc: string
}

export interface ResetPasswordInput {
  token: string
  password: string
}

/** Rute ke langkah login berikutnya setelah password atau kode 2FA diterima. */
const nextSchema = z.object({ next: z.enum(['done', 'mfa_verify', 'mfa_setup']) })

// KONTRAK: bentuk respons di bawah adalah perkiraan dari docs/04-api.md.
const meSchema = z.object({
  user: z.object({ id: z.string(), email: z.string(), name: z.string() }),
  roles: z.array(z.string()).default([]),
})

const setupSchema = z.object({
  secret: z.string().min(1),
  qr_image: z.string().min(1),
})

const enableSchema = z.object({
  recovery_codes: z.array(z.string().min(1)).length(10),
})

const BASE = '/api/v1/auth'

interface LooseInit {
  body?: unknown
  signal?: AbortSignal
}
type LooseMethod = (
  path: string,
  init?: LooseInit,
) => Promise<{ data?: unknown; error?: unknown; response: Response }>

/** `api` tanpa tipe path; dihapus setelah kontrak auth tersedia. */
const loose = api as unknown as { GET: LooseMethod; POST: LooseMethod }

async function send(method: 'GET' | 'POST', path: string, init: LooseInit = {}): Promise<unknown> {
  const { data, error, response } = await loose[method](`${BASE}${path}`, init)
  if (!response.ok) {
    throw new ApiError(response.status, isProblem(error) ? error : undefined, { cause: error })
  }
  return data
}

export async function login(input: LoginInput): Promise<LoginNext> {
  const data = await send('POST', '/login', { body: input })
  return nextSchema.parse(data).next
}

export async function verifySecondFactor(input: SecondFactorInput): Promise<LoginNext> {
  const body = input.kind === 'totp' ? { code: input.code } : { recovery_code: input.code }
  const data = await send('POST', '/2fa/verify', { body })
  // KONTRAK: bila respons verifikasi kosong (204), anggap login selesai.
  return data === undefined ? 'done' : nextSchema.parse(data).next
}

export async function logout(): Promise<void> {
  await send('POST', '/logout')
}

/** Pengguna yang sedang login, atau `null` bila belum login (401). */
export async function getCurrentUser(signal?: AbortSignal): Promise<CurrentUser | null> {
  try {
    const data = await send('GET', '/me', signal ? { signal } : {})
    const me = meSchema.parse(data)
    return { ...me.user, roles: me.roles }
  } catch (error) {
    if (error instanceof ApiError && error.status === 401) {
      return null
    }
    throw error
  }
}

export async function startTotpSetup(): Promise<TotpSetup> {
  const data = setupSchema.parse(await send('POST', '/2fa/setup'))
  return { secret: data.secret, qrImageSrc: data.qr_image }
}

/** Mengaktifkan 2FA; mengembalikan 10 kode pemulihan yang hanya tampil sekali. */
export async function enableTotp(code: string): Promise<readonly string[]> {
  const data = await send('POST', '/2fa/enable', { body: { code } })
  return enableSchema.parse(data).recovery_codes
}

export async function requestPasswordReset(email: string): Promise<void> {
  await send('POST', '/password/forgot', { body: { email } })
}

export async function resetPassword(input: ResetPasswordInput): Promise<void> {
  await send('POST', '/password/reset', { body: input })
}
