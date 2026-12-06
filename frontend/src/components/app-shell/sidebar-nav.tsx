import { Link } from '@tanstack/react-router'

import type { NavGroup } from '@/features/access/menu'
import { MENU_ICONS } from '@/features/access/menu-icons'
import { cn } from '@/lib/utils'

/**
 * Menu per peran dari `useNavigation()`: grup Saya lalu Area kerja, urutan dari server.
 * Menu tanpa akses tidak pernah dirender (disembunyikan, bukan dinonaktifkan).
 */
export function SidebarNav({
  groups,
  collapsed = false,
  idPrefix,
  onNavigate,
}: {
  readonly groups: readonly NavGroup[]
  /** Hanya ikon (desktop diciutkan); label tetap terbaca pembaca layar. */
  readonly collapsed?: boolean
  /** Awalan id judul grup; berbeda antara sidebar dan drawer agar id tidak ganda. */
  readonly idPrefix: string
  readonly onNavigate?: () => void
}) {
  return (
    <nav aria-label="Menu utama" className="flex flex-col gap-5">
      {groups.map((group) => {
        const headingId = `${idPrefix}-${group.group}`
        return (
          <section key={group.group} aria-labelledby={headingId} className="flex flex-col gap-0.5">
            <h2
              id={headingId}
              className={cn(
                'px-2.5 pb-1 text-caption font-semibold text-ink-muted',
                collapsed && 'sr-only',
              )}
            >
              {group.label}
            </h2>
            <ul className="flex flex-col gap-0.5">
              {group.items.map((item) => {
                const Icon = MENU_ICONS[item.code]
                return (
                  <li key={item.code}>
                    <Link
                      to={item.to}
                      activeOptions={{ exact: item.to === '/' }}
                      title={collapsed ? item.label : undefined}
                      onClick={onNavigate}
                      className={cn(
                        'flex h-10 items-center gap-2.5 rounded-md px-2.5 text-body text-ink transition-colors hover:bg-surface-page lg:h-9',
                        'aria-[current=page]:bg-brand-50 aria-[current=page]:font-semibold aria-[current=page]:text-brand-600',
                        collapsed && 'justify-center px-0',
                      )}
                    >
                      <Icon aria-hidden="true" className="size-5 shrink-0" strokeWidth={1.75} />
                      <span className={cn('truncate', collapsed && 'sr-only')}>{item.label}</span>
                    </Link>
                  </li>
                )
              })}
            </ul>
          </section>
        )
      })}
    </nav>
  )
}
