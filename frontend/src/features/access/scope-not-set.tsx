import { Info } from 'lucide-react'
import { useId } from 'react'

/**
 * Isi kosong area kerja untuk HR Admin / Payroll Admin yang belum diberi lingkup data
 * (`docs/06-modules.md#rbac`). Pakai `useScopeMissing()` untuk memutuskan kapan menampilkannya.
 */
export function ScopeNotSetNotice() {
  const titleId = useId()
  return (
    <section
      role="status"
      aria-labelledby={titleId}
      className="flex items-start gap-3 rounded-lg border border-status-kuning-line bg-status-kuning-bg p-4 text-status-kuning-fg"
    >
      <Info aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
      <div className="flex flex-col gap-1">
        <h2 id={titleId} className="text-sm font-semibold">
          Lingkup data belum diatur
        </h2>
        <p className="text-sm">
          Data area kerja belum bisa ditampilkan karena Anda belum diberi entitas, cabang, atau
          departemen. Minta Super Admin mengatur lingkup data Anda di Pengaturan, bagian Pengguna &
          peran.
        </p>
      </div>
    </section>
  )
}
