import { useSuspenseQuery } from '@tanstack/react-query'

import { meQueryOptions } from '@/features/auth/session'

import { isScopeMissing, navigationFor } from './menu'

/**
 * Menu sidebar pengguna yang sedang masuk, per grup Saya / Area kerja, dalam urutan dari server.
 * Hanya untuk halaman di balik guard login (data `GET /auth/me` sudah ada di cache).
 */
export function useNavigation() {
  return useSuspenseQuery({ ...meQueryOptions, select: navigationFor }).data
}

/** Benar bila data area kerja pengguna kosong karena lingkup data belum diatur. */
export function useScopeMissing(): boolean {
  return useSuspenseQuery({ ...meQueryOptions, select: isScopeMissing }).data
}
