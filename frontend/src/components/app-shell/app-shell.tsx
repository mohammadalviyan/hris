import { useQuery, useSuspenseQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { Menu, PanelLeftClose, PanelLeftOpen, X } from 'lucide-react'
import { type ReactNode, useState } from 'react'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import type { Me, NavGroup } from '@/features/access/menu'
import { useNavigation } from '@/features/access/use-access'
import { meQueryOptions, tenantQueryOptions } from '@/features/auth/session'
import { WorkContextPicker } from '@/features/work-context/work-context-picker'
import { WorkContextProvider } from '@/features/work-context/work-context-provider'
import type { WorkContextOptionsQuery } from '@/features/work-context/work-context-source'
import { cn } from '@/lib/utils'

import { SidebarNav } from './sidebar-nav'
import { UserMenu } from './user-menu'

const COLLAPSED_KEY = 'hris.sidebar.collapsed'

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSED_KEY) === '1'
  } catch {
    return false
  }
}

function writeCollapsed(collapsed: boolean): void {
  try {
    if (collapsed) localStorage.setItem(COLLAPSED_KEY, '1')
    else localStorage.removeItem(COLLAPSED_KEY)
  } catch {
    // Penyimpanan diblokir: pilihan berlaku sampai halaman dimuat ulang.
  }
}

/**
 * Bingkai semua halaman setelah login (docs/07-ui-screens.md#navigasi): sidebar per peran
 * (Saya / Area kerja, bisa diciutkan; drawer di bawah 1024 px), header tetap dengan pemilih
 * entitas/cabang dan menu profil. Halaman modul cukup merender isinya; `<main>` disediakan di sini.
 */
export function AppShell({
  children,
  workContextQuery,
}: {
  readonly children: ReactNode
  readonly workContextQuery?: WorkContextOptionsQuery
}) {
  const me = useSuspenseQuery(meQueryOptions).data
  if (!me) {
    // Guard `appRoute` sudah memastikan pengguna masuk; tanpa sesi tidak ada shell.
    return null
  }
  return (
    <WorkContextProvider me={me} {...(workContextQuery ? { optionsQuery: workContextQuery } : {})}>
      <ShellFrame me={me}>{children}</ShellFrame>
    </WorkContextProvider>
  )
}

function ShellFrame({ me, children }: { readonly me: Me; readonly children: ReactNode }) {
  const groups = useNavigation()
  const tenant = useQuery({ ...tenantQueryOptions, throwOnError: false })
  const [collapsed, setCollapsed] = useState(readCollapsed)
  const [drawerOpen, setDrawerOpen] = useState(false)
  const pathname = useRouterState({ select: (state) => state.location.pathname })

  // Drawer tertutup setelah berpindah halaman (termasuk lewat tombol kembali browser).
  const [shownPath, setShownPath] = useState(pathname)
  if (shownPath !== pathname) {
    setShownPath(pathname)
    setDrawerOpen(false)
  }

  const companyName = tenant.data?.name

  return (
    <div className="min-h-dvh bg-surface-page lg:flex">
      <a
        href="#konten-utama"
        className="sr-only z-[70] rounded-md bg-surface px-4 py-2 font-semibold text-brand-600 shadow-dialog focus:not-sr-only focus:fixed focus:top-3 focus:left-3"
      >
        Lewati ke konten utama
      </a>

      <aside
        data-collapsed={collapsed || undefined}
        className={cn(
          'sticky top-0 hidden h-dvh shrink-0 flex-col border-r border-line bg-surface lg:flex',
          collapsed ? 'w-sidebar-collapsed' : 'w-sidebar',
        )}
      >
        <div
          className={cn(
            'flex h-header shrink-0 items-center border-b border-line',
            collapsed ? 'justify-center px-2' : 'px-4',
          )}
        >
          <Brand companyName={companyName} collapsed={collapsed} />
        </div>
        <div className={cn('flex-1 overflow-y-auto py-4', collapsed ? 'px-2' : 'px-3')}>
          <SidebarNav groups={groups} collapsed={collapsed} idPrefix="sidebar" />
        </div>
        <div className={cn('border-t border-line py-2', collapsed ? 'px-2' : 'px-3')}>
          <Button
            variant="ghost"
            size="sm"
            aria-expanded={!collapsed}
            className={cn(
              'w-full text-ink-muted',
              collapsed ? 'justify-center px-0' : 'justify-start',
            )}
            onClick={() => {
              setCollapsed((value) => {
                writeCollapsed(!value)
                return !value
              })
            }}
          >
            {collapsed ? (
              <PanelLeftOpen aria-hidden="true" className="size-5" />
            ) : (
              <PanelLeftClose aria-hidden="true" className="size-5" />
            )}
            <span className={cn(collapsed && 'sr-only')}>
              {collapsed ? 'Lebarkan menu' : 'Ciutkan menu'}
            </span>
          </Button>
        </div>
      </aside>

      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 flex h-header-mobile shrink-0 items-center gap-2 border-b border-line bg-surface px-3 sm:gap-3 lg:h-header lg:px-6">
          <Dialog open={drawerOpen} onOpenChange={setDrawerOpen}>
            <DialogTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                className="-ml-1 lg:hidden"
                aria-label="Buka menu"
              >
                <Menu aria-hidden="true" className="size-5" />
              </Button>
            </DialogTrigger>
            <MobileDrawer
              groups={groups}
              companyName={companyName}
              onNavigate={() => {
                setDrawerOpen(false)
              }}
            />
          </Dialog>
          <div className="flex min-w-0 flex-1 items-center gap-3">
            <WorkContextPicker className="w-auto max-w-80" />
          </div>
          <UserMenu user={me.user} />
        </header>
        <main
          id="konten-utama"
          tabIndex={-1}
          className="flex min-w-0 flex-1 flex-col gap-5 px-4 py-5 outline-none sm:px-6 sm:py-6"
        >
          {children}
        </main>
      </div>
    </div>
  )
}

/** Menu di bawah 1024 px: drawer dari kiri berisi navigasi yang sama dengan sidebar. */
function MobileDrawer({
  groups,
  companyName,
  onNavigate,
}: {
  readonly groups: readonly NavGroup[]
  readonly companyName: string | undefined
  readonly onNavigate: () => void
}) {
  return (
    <DialogContent
      className={cn(
        'top-0 left-0 h-dvh max-h-dvh w-[min(20rem,calc(100vw-3rem))] max-w-none translate-x-0 translate-y-0 rounded-none border-r border-line shadow-panel',
        'data-[state=open]:slide-in-from-left lg:hidden',
      )}
    >
      <div className="flex h-header-mobile shrink-0 items-center justify-between gap-2 border-b border-line px-4">
        <DialogTitle className="sr-only">Menu</DialogTitle>
        <DialogDescription className="sr-only">
          Navigasi halaman sesuai peran Anda.
        </DialogDescription>
        <Brand companyName={companyName} collapsed={false} />
        <DialogClose
          aria-label="Tutup menu"
          className="-mr-2 flex size-control-lg shrink-0 cursor-pointer items-center justify-center rounded-md text-ink-muted hover:bg-surface-page"
        >
          <X aria-hidden="true" className="size-5" />
        </DialogClose>
      </div>
      <div className="flex-1 overflow-y-auto px-3 py-4">
        <SidebarNav groups={groups} idPrefix="drawer" onNavigate={onNavigate} />
      </div>
    </DialogContent>
  )
}

function Brand({
  companyName,
  collapsed,
}: {
  readonly companyName: string | undefined
  readonly collapsed: boolean
}) {
  return (
    <div className="flex min-w-0 items-center gap-2.5">
      <span aria-hidden="true" className="size-8 shrink-0 rounded-[7px] bg-brand-600" />
      <div className={cn('flex min-w-0 flex-col', collapsed && 'sr-only')}>
        <span className="text-title-2 font-bold text-ink">HRIS</span>
        {companyName ? (
          <span className="truncate text-caption text-ink-muted">{companyName}</span>
        ) : null}
      </div>
    </div>
  )
}
