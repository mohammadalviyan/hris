import { Outlet } from '@tanstack/react-router'

import { AppShell } from '@/components/app-shell/app-shell'

/** Layout semua route setelah login: halaman dirender di dalam AppShell. */
export function AppLayout() {
  return (
    <AppShell>
      <Outlet />
    </AppShell>
  )
}
