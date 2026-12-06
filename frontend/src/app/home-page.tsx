import { useSuspenseQuery } from '@tanstack/react-query'

import { PageHeader } from '@/components/page-header'
import { ScopeNotSetNotice } from '@/features/access/scope-not-set'
import { useNavigation, useScopeMissing } from '@/features/access/use-access'
import { meQueryOptions } from '@/features/auth/session'
import { formatDate } from '@/lib/format'

/**
 * Beranda (`/`), terbuka untuk semua pengguna yang masuk. Isi D01/D02 dibangun di modulnya;
 * sementara beranda menyapa pengguna dan memberi tahu bila lingkup data belum diatur.
 */
export function HomePage() {
  const { data: user } = useSuspenseQuery(meQueryOptions)
  const navigation = useNavigation()
  const scopeMissing = useScopeMissing()
  const hasWorkArea = navigation.some((group) => group.group === 'work')
  const today = formatDate(new Date())

  return (
    <>
      <PageHeader
        title={`Selamat datang, ${user?.user.name ?? user?.user.email ?? ''}`}
        description={`Hari ini ${today}. Ringkasan beranda sedang disiapkan.`}
      />
      {hasWorkArea && scopeMissing ? <ScopeNotSetNotice /> : null}
    </>
  )
}
