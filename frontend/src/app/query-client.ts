import { QueryClient, type QueryClientConfig } from '@tanstack/react-query'

import { ApiError } from '@/api/client'
import { isForbiddenError } from '@/features/access/forbidden'

const MAX_RETRIES = 3

/** Error 4xx (403, 404, 422, ...) tidak akan berubah bila diulang; gangguan jaringan/5xx diulang. */
function shouldRetry(failureCount: number, error: unknown): boolean {
  if (error instanceof ApiError && error.status >= 400 && error.status < 500) return false
  return failureCount < MAX_RETRIES
}

/**
 * Query dan mutation yang ditolak API dengan 403 `forbidden` dilempar ke error boundary route,
 * yang menampilkan "Tidak punya akses" (`app/page-error.tsx`) alih-alih error umum. Halaman yang
 * ingin menangani 403 sendiri (mis. pesan di dalam form) memasang `throwOnError: false` lalu
 * memakai `isForbiddenError`.
 */
export function createQueryClient(config: QueryClientConfig = {}): QueryClient {
  return new QueryClient({
    ...config,
    defaultOptions: {
      ...config.defaultOptions,
      queries: {
        staleTime: 30_000,
        refetchOnWindowFocus: false,
        retry: shouldRetry,
        throwOnError: isForbiddenError,
        ...config.defaultOptions?.queries,
      },
      mutations: {
        throwOnError: isForbiddenError,
        ...config.defaultOptions?.mutations,
      },
    },
  })
}
