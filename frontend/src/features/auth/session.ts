import { type QueryClient, queryOptions } from '@tanstack/react-query'

import { getCurrentUser } from './auth-api'

export const authKeys = {
  all: ['auth'] as const,
  me: ['auth', 'me'] as const,
  totpSetup: ['auth', 'totp-setup'] as const,
}

/** `GET /auth/me`: `null` berarti belum login. */
export const meQueryOptions = queryOptions({
  queryKey: authKeys.me,
  queryFn: ({ signal }) => getCurrentUser(signal),
  staleTime: 60_000,
  retry: false,
})

/**
 * Dipanggil setelah login, logout, atau reset password: data sesi lama dibuang agar guard
 * membaca ulang `GET /auth/me` dari server.
 */
export function forgetSession(queryClient: QueryClient): void {
  queryClient.removeQueries({ queryKey: authKeys.all })
}
