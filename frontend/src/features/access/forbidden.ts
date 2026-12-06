import { ApiError } from '@/api/client'

import { hasMenu, type Me, type MenuCode } from './menu'

const CSRF_PROBLEM = 'urn:hris:problem:csrf'

/** Dilempar guard route bila kode menu route tidak ada di `me.menu`. */
export class AccessDeniedError extends Error {
  readonly menu: MenuCode

  constructor(menu: MenuCode) {
    super(`Tidak punya akses ke menu ${menu}`)
    this.name = 'AccessDeniedError'
    this.menu = menu
  }
}

/**
 * Benar untuk penolakan hak akses: guard route, atau API 403 `urn:hris:problem:forbidden`.
 * 403 `csrf` bukan soal hak akses (token CSRF salah), jadi tidak termasuk.
 */
export function isForbiddenError(error: unknown): boolean {
  if (error instanceof AccessDeniedError) return true
  if (!(error instanceof ApiError) || error.status !== 403) return false
  return error.problem?.type !== CSRF_PROBLEM
}

/** Guard route: lempar `AccessDeniedError` bila `code` tidak ada di menu pengguna. */
export function requireMenu(user: Me, code: MenuCode): void {
  if (!hasMenu(user, code)) {
    throw new AccessDeniedError(code)
  }
}
