import type { QueryClient } from '@tanstack/react-query'
import {
  createRootRouteWithContext,
  createRoute,
  createRouter,
  Outlet,
  redirect,
  type RouterHistory,
} from '@tanstack/react-router'

import { ApiError } from '@/api/client'
import { ForgotPasswordPage } from '@/features/auth/forgot-password-page'
import { LOGIN_NOTICES, type LoginNotice, validateNextSearch } from '@/features/auth/redirect'
import { meQueryOptions, tenantQueryOptions } from '@/features/auth/session'
import { SystemStatusPage } from '@/features/system-status/system-status-page'

import { HomePage } from './home-page'
import { NotFoundPage } from './not-found-page'
import {
  InviteRoute,
  LoginRoute,
  ResetRoute,
  RouteError,
  SetupRoute,
  VerifyRoute,
} from './route-components'

export interface RouterContext {
  queryClient: QueryClient
}

const rootRoute = createRootRouteWithContext<RouterContext>()({
  component: Outlet,
  notFoundComponent: NotFoundPage,
})

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/masuk',
  validateSearch: (
    search: Record<string, unknown>,
  ): { next?: string | undefined; notice?: LoginNotice | undefined } => ({
    ...validateNextSearch(search),
    notice: LOGIN_NOTICES.find((value) => value === search.notice),
  }),
  // Subdomain tidak dikenal (404 dari /auth/tenant) ditampilkan sebagai "Perusahaan tidak
  // ditemukan". Pengguna yang sudah login langsung diteruskan. Gangguan lain tidak menghalangi
  // form login: nama perusahaan saja yang tidak tampil.
  beforeLoad: async ({ context, search }) => {
    const [tenant, user] = await Promise.allSettled([
      context.queryClient.query(tenantQueryOptions),
      context.queryClient.query(meQueryOptions),
    ])
    if (
      tenant.status === 'rejected' &&
      tenant.reason instanceof ApiError &&
      tenant.reason.status === 404
    ) {
      throw tenant.reason
    }
    if (user.status === 'fulfilled' && user.value) {
      // eslint-disable-next-line @typescript-eslint/only-throw-error -- redirect TanStack Router dilempar sebagai objek
      throw redirect({ href: search.next ?? '/', replace: true })
    }
  },
  errorComponent: RouteError,
  component: LoginRoute,
})

const verifyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/masuk/verifikasi',
  validateSearch: validateNextSearch,
  component: VerifyRoute,
})

const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/masuk/aktifkan-2fa',
  validateSearch: validateNextSearch,
  component: SetupRoute,
})

const forgotRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/lupa-password',
  component: ForgotPasswordPage,
})

// Tautan email memakai fragment (`#token=...`) agar token tidak tercatat di log server/proxy.
const resetRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/atur-ulang-password',
  component: ResetRoute,
})

const inviteRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/undangan',
  component: InviteRoute,
})

const statusRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/status-sistem',
  component: SystemStatusPage,
})

/**
 * Guard semua halaman setelah login: `GET /auth/me`; belum login (401) diarahkan ke /masuk
 * dengan `next` = alamat yang dibuka agar pengguna kembali ke sana setelah masuk.
 */
const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: 'app',
  beforeLoad: async ({ context, location }) => {
    const user = await context.queryClient.query(meQueryOptions)
    if (!user) {
      // eslint-disable-next-line @typescript-eslint/only-throw-error -- redirect TanStack Router dilempar sebagai objek
      throw redirect({ to: '/masuk', search: validateNextSearch({ next: location.href }) })
    }
    return { user }
  },
  errorComponent: RouteError,
  component: Outlet,
})

const homeRoute = createRoute({
  getParentRoute: () => appRoute,
  path: '/',
  component: HomePage,
})

const routeTree = rootRoute.addChildren([
  loginRoute,
  verifyRoute,
  setupRoute,
  forgotRoute,
  resetRoute,
  inviteRoute,
  statusRoute,
  appRoute.addChildren([homeRoute]),
])

/** `history` diisi di test (memory history); default riwayat browser. */
export function createAppRouter(queryClient: QueryClient, history?: RouterHistory) {
  return createRouter({
    routeTree,
    context: { queryClient },
    defaultPreload: 'intent',
    // Data sesi dikelola TanStack Query; router tidak menyimpan cache preload sendiri.
    defaultPreloadStaleTime: 0,
    ...(history ? { history } : {}),
  })
}

export type AppRouter = ReturnType<typeof createAppRouter>

declare module '@tanstack/react-router' {
  interface Register {
    router: AppRouter
  }
}
