/**
 * Parameter `next`: alamat tujuan setelah login. Hanya path relatif di origin yang sama yang
 * diterima, agar tautan login tidak bisa dipakai untuk mengalihkan pengguna ke situs lain.
 */
export const DEFAULT_AFTER_LOGIN = '/'

const AUTH_PATHS = ['/masuk', '/lupa-password', '/atur-ulang-password', '/undangan']

export function safeNext(value: unknown): string | undefined {
  if (typeof value !== 'string' || value.length === 0 || value.length > 2048) return undefined
  // Hanya "/x", bukan "//host" atau "/\host" (dibaca browser sebagai URL lain).
  if (!value.startsWith('/') || value.startsWith('//') || value.startsWith('/\\')) return undefined
  if (Array.from(value).some((char) => char.charCodeAt(0) < 0x20)) return undefined
  let url: URL
  try {
    url = new URL(value, 'http://hris.invalid')
  } catch {
    return undefined
  }
  if (url.origin !== 'http://hris.invalid') return undefined
  if (AUTH_PATHS.some((path) => url.pathname === path || url.pathname.startsWith(`${path}/`))) {
    return undefined
  }
  return `${url.pathname}${url.search}${url.hash}`
}

/** Search param halaman auth yang membawa `next`. */
export interface NextSearch {
  next?: string | undefined
}

/**
 * `next` selalu ditulis (juga sebagai `undefined`): route root meneruskan search mentah, jadi
 * nilai yang ditolak harus ditimpa, bukan sekadar dihilangkan.
 */
export function validateNextSearch(search: Record<string, unknown>): NextSearch {
  return { next: safeNext(search.next) }
}

/** Pesan sekali tampil di halaman login setelah aksi tertentu. */
export const LOGIN_NOTICES = ['password-reset', 'password-set', 'signed-out'] as const
export type LoginNotice = (typeof LOGIN_NOTICES)[number]
