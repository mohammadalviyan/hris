import { Link } from '@tanstack/react-router'
import { Activity, ChevronDown, LogOut } from 'lucide-react'

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import type { Me } from '@/features/access/menu'
import { useSignOut } from '@/features/auth/use-sign-out'

/** Dua huruf awal nama untuk avatar ("Rizky Pratama" → "RP"). */
function initials(text: string): string {
  const words = text.split(/[\s@._-]+/).filter(Boolean)
  const letters = words.length > 1 ? [words[0], words[1]] : [words[0]]
  return letters
    .map((word) => word?.charAt(0) ?? '')
    .join('')
    .toUpperCase()
}

/** Menu profil di kanan header: nama, email, Status sistem, Keluar. */
export function UserMenu({ user }: { readonly user: Me['user'] }) {
  const signOut = useSignOut()
  const displayName = user.name ?? user.email
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        className="flex h-control-md max-w-56 min-w-0 cursor-pointer items-center gap-2 rounded-md px-1.5 text-body text-ink hover:bg-surface-page"
        aria-busy={signOut.isPending || undefined}
      >
        <span
          aria-hidden="true"
          className="flex size-8 shrink-0 items-center justify-center rounded-full bg-brand-50 text-caption font-bold text-brand-600"
        >
          {initials(displayName)}
        </span>
        <span className="sr-only">Menu akun </span>
        <span className="hidden truncate font-semibold md:inline">{displayName}</span>
        <ChevronDown
          aria-hidden="true"
          className="hidden size-4 shrink-0 text-ink-muted md:block"
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64">
        <DropdownMenuLabel className="flex flex-col gap-0.5 font-normal">
          <span className="truncate text-body font-semibold text-ink">{displayName}</span>
          {user.name ? (
            <span className="truncate text-caption text-ink-muted">{user.email}</span>
          ) : null}
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link to="/status-sistem">
            <Activity aria-hidden="true" />
            Lihat status sistem
          </Link>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onSelect={(event) => {
            event.preventDefault()
            if (!signOut.isPending) signOut.mutate()
          }}
        >
          <LogOut aria-hidden="true" />
          {signOut.isPending ? 'Keluar…' : 'Keluar'}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
