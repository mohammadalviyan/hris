/** Skema form auth (docs/06-modules.md, bagian Auth). Pesan dalam Bahasa Indonesia. */
import { z } from 'zod'

export const PASSWORD_MIN = 12
export const PASSWORD_MAX = 128

/** Panjang dalam karakter Unicode (code point), sama dengan hitungan rune di server. */
export function charLength(value: string): number {
  return Array.from(value).length
}

const emailField = z
  .string()
  .trim()
  .min(1, 'Isi email kerja Anda.')
  .pipe(z.email('Format email belum benar, contoh: nama@perusahaan.co.id.'))

export const loginSchema = z.object({
  email: emailField,
  password: z
    .string()
    .min(1, 'Isi password Anda.')
    .refine((value) => charLength(value) <= PASSWORD_MAX, {
      error: `Password maksimal ${PASSWORD_MAX} karakter.`,
    }),
  remember: z.boolean(),
})
export type LoginValues = z.infer<typeof loginSchema>

export const forgotPasswordSchema = z.object({ email: emailField })
export type ForgotPasswordValues = z.infer<typeof forgotPasswordSchema>

export const TOTP_PATTERN = /^\d{6}$/

export const totpCodeSchema = z.object({
  code: z
    .string()
    .transform((value) => value.replace(/\s+/g, ''))
    .pipe(z.string().regex(TOTP_PATTERN, 'Masukkan 6 digit kode dari aplikasi authenticator.')),
})
export type TotpCodeValues = z.input<typeof totpCodeSchema>

export const recoveryCodeSchema = z.object({
  code: z.string().trim().min(1, 'Masukkan salah satu kode pemulihan Anda.'),
})
export type RecoveryCodeValues = z.input<typeof recoveryCodeSchema>

function sameAsEmail(password: string, email: string): boolean {
  return password.trim().toLowerCase() === email.trim().toLowerCase()
}

/**
 * Password baru: 12–128 karakter, tidak sama dengan email, tanpa aturan komposisi.
 * `email` diisi bila diketahui di halaman; server tetap memeriksa aturan yang sama.
 */
export function newPasswordSchema(email?: string) {
  return z
    .object({
      password: z
        .string()
        .refine((value) => charLength(value) >= PASSWORD_MIN, {
          error: `Password minimal ${PASSWORD_MIN} karakter.`,
        })
        .refine((value) => charLength(value) <= PASSWORD_MAX, {
          error: `Password maksimal ${PASSWORD_MAX} karakter.`,
        })
        .refine((value) => email === undefined || !sameAsEmail(value, email), {
          error: 'Password tidak boleh sama dengan email.',
        }),
      confirm: z.string().min(1, 'Ulangi password baru Anda.'),
    })
    .refine((values) => values.confirm === '' || values.password === values.confirm, {
      path: ['confirm'],
      error: 'Password tidak sama. Ketik ulang password yang sama.',
    })
}
export type NewPasswordValues = z.infer<ReturnType<typeof newPasswordSchema>>
