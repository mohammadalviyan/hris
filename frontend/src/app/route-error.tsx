import { useRouter } from '@tanstack/react-router'

import { SessionErrorPage } from '@/features/auth/session-error-page'

/** Error saat memeriksa sesi atau tenant sebelum halaman (dan AppShell) tampil. */
export function RouteError({ error }: { readonly error: unknown }) {
  const router = useRouter()
  return <SessionErrorPage error={error} onRetry={() => void router.invalidate()} />
}
