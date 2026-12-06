import { Link } from '@tanstack/react-router'

import { MENU_ROUTES, type MenuCode } from '@/features/access/menu'
import { ScopeNotSetNotice } from '@/features/access/scope-not-set'
import { useNavigation, useScopeMissing } from '@/features/access/use-access'
import { linkClass } from '@/features/auth/auth-ui-utils'

/**
 * Halaman sementara untuk menu yang modulnya belum dibangun. Route-nya sudah terdaftar dan
 * dijaga guard menu, jadi akses langsung tanpa hak tetap berakhir di "Tidak punya akses".
 */
export function MenuPlaceholderPage({ code }: { readonly code: MenuCode }) {
  const navigation = useNavigation()
  const scopeMissing = useScopeMissing()
  const inWorkArea = navigation.some(
    (group) => group.group === 'work' && group.items.some((item) => item.code === code),
  )

  return (
    <main className="mx-auto flex min-h-dvh max-w-xl flex-col justify-center gap-4 px-4 py-12">
      <h1 className="text-title-1 font-bold text-ink">{MENU_ROUTES[code].label}</h1>
      {inWorkArea && scopeMissing ? (
        <ScopeNotSetNotice />
      ) : (
        <p className="text-sm text-ink-muted">Halaman ini sedang disiapkan.</p>
      )}
      <Link to="/" className={linkClass}>
        Kembali ke beranda
      </Link>
    </main>
  )
}
