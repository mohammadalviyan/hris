import { Construction } from 'lucide-react'

import { EmptyState } from '@/components/empty-state'
import { PageHeader } from '@/components/page-header'
import { MENU_ROUTES, type MenuCode } from '@/features/access/menu'
import { ScopeNotSetNotice } from '@/features/access/scope-not-set'
import { useNavigation, useScopeMissing } from '@/features/access/use-access'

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
    <>
      <PageHeader title={MENU_ROUTES[code].label} />
      {inWorkArea && scopeMissing ? (
        <ScopeNotSetNotice />
      ) : (
        <div className="rounded-lg border border-line bg-surface shadow-card">
          <EmptyState
            icon={Construction}
            title="Halaman ini sedang disiapkan"
            description="Menu sudah tersedia untuk peran Anda. Isinya hadir di rilis berikutnya."
          />
        </div>
      )}
    </>
  )
}
