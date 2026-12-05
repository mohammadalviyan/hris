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
import { meQueryOptions } from '@/features/auth/session'
import { SystemStatusPage } from '@/features/system-status/system-status-page'

import { HomePage } from './home-page'
import { NotFoundPage } from './not-found-page'
import { LoginRoute, ResetRoute, RouteError, SetupRoute, VerifyRoute } from './route-components'

export interface RouterContext {
  queryClient: QueryClient
}

const rootRoute = createRootRouteWithContext<RouterContext>()({
  component: Outlet,
  notFoundComponent: NotFoundPage,
})

const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login',
  validateSearch: (
    search: Record<string, unknown>,
  ): { next?: string | undefined; notice?: LoginNotice | undefined } => ({
    ...validateNextSearch(search),
    notice: LOGIN_NOTICES.find((value) => value === search.notice),
  }),
  // Pengguna yang sudah login langsung diteruskan. Subdomain tidak dikenal (404) ditampilkan
  // sebagai "Perusahaan tidak ditemukan"; gangguan lain tidak menghalangi form login.
  beforeLoad: async ({ context, search }) => {
    let user
    try {
      user = await context.queryClient.query(meQueryOptions)
    } catch (error) {
      if (error instanceof ApiError && error.status === 404) throw error
      return
    }
    if (user) {
      // eslint-disable-next-line @typescript-eslint/only-throw-error -- redirect TanStack Router dilempar sebagai objek
      throw redirect({ href: search.next ?? '/', replace: true })
    }
  },
  errorComponent: RouteError,
  component: LoginRoute,
})

const verifyRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login/verify',
  validateSearch: validateNextSearch,
  component: VerifyRoute,
})

const setupRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/login/setup-2fa',
  validateSearch: validateNextSearch,
  component: SetupRoute,
})

const forgotRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/forgot-password',
  component: ForgotPasswordPage,
})

const resetRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/reset-password',
  validateSearch: (search: Record<string, unknown>): { token?: string | undefined } => ({
    token: typeof search.token === 'string' && search.token !== '' ? search.token : undefined,
  }),
  component: ResetRoute,
})

const statusRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/status',
  component: SystemStatusPage,
})

/**
 * Guard semua halaman setelah login: `GET /auth/me`; belum login (401) diarahkan ke /login
 * dengan `next` = alamat yang dibuka agar pengguna kembali ke sana setelah masuk.
 */
const appRoute = createRoute({
  getParentRoute: () => rootRoute,
  id: 'app',
  beforeLoad: async ({ context, location }) => {
    const user = await context.queryClient.query(meQueryOptions)
    if (!user) {
      // eslint-disable-next-line @typescript-eslint/only-throw-error -- redirect TanStack Router dilempar sebagai objek
      throw redirect({ to: '/login', search: validateNextSearch({ next: location.href }) })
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
