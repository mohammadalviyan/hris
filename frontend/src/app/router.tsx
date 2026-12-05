import { createRootRoute, createRoute, createRouter, Outlet } from '@tanstack/react-router'

import { SystemStatusPage } from '@/features/system-status/system-status-page'

import { NotFoundPage } from './not-found-page'

const rootRoute = createRootRoute({
  component: Outlet,
  notFoundComponent: NotFoundPage,
})

const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: '/',
  component: SystemStatusPage,
})

const routeTree = rootRoute.addChildren([indexRoute])

export function createAppRouter() {
  return createRouter({ routeTree, defaultPreload: 'intent' })
}

export type AppRouter = ReturnType<typeof createAppRouter>

declare module '@tanstack/react-router' {
  interface Register {
    router: AppRouter
  }
}
