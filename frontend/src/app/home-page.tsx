import { useMutation, useQueryClient, useSuspenseQuery } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { LogOut } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { logout } from '@/features/auth/auth-api'
import { forgetSession, meQueryOptions } from '@/features/auth/session'

/** Beranda sementara setelah login; app shell dan menu per peran dibangun di HRIS-006. */
export function HomePage() {
  const { data: user } = useSuspenseQuery(meQueryOptions)
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const signOut = useMutation({
    mutationFn: logout,
    onSettled: async () => {
      // Keluar selalu membersihkan data lokal, juga bila server sudah tidak mengenali sesi.
      queryClient.clear()
      forgetSession(queryClient)
      await navigate({ to: '/masuk', search: { notice: 'signed-out' }, replace: true })
    },
  })

  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-6 px-4 py-12">
      <header className="flex flex-col gap-1">
        <p className="text-sm font-semibold text-brand-600">HRIS</p>
        <h1 className="text-title-1 font-bold text-ink">
          Selamat datang, {user?.user.name ?? user?.user.email}
        </h1>
        <p className="text-sm text-ink-muted">Anda masuk sebagai {user?.user.email}.</p>
      </header>
      <div className="flex flex-wrap items-center gap-4">
        <Button
          variant="outline"
          aria-busy={signOut.isPending || undefined}
          onClick={() => {
            if (!signOut.isPending) signOut.mutate()
          }}
        >
          <LogOut aria-hidden="true" />
          {signOut.isPending ? 'Keluar…' : 'Keluar'}
        </Button>
        <Link
          to="/status-sistem"
          className="text-sm font-semibold text-brand-600 underline-offset-4 hover:underline"
        >
          Status sistem
        </Link>
      </div>
    </main>
  )
}
