import { CircleAlert, CircleCheck, Info, TriangleAlert, X } from 'lucide-react'
import type { ReactNode } from 'react'

import { cn } from '@/lib/utils'

export type BannerTone = 'info' | 'warning' | 'error' | 'success'

const toneClass: Record<BannerTone, string> = {
  info: 'border-status-biru-fg/25 bg-status-biru-bg text-status-biru-fg',
  warning: 'border-status-kuning-line bg-status-kuning-bg text-status-kuning-fg',
  error: 'border-status-merah-fg bg-status-merah-bg text-status-merah-fg',
  success: 'border-status-hijau-fg/30 bg-status-hijau-bg text-status-hijau-fg',
}

const toneIcon: Record<BannerTone, typeof Info> = {
  info: Info,
  warning: TriangleAlert,
  error: CircleAlert,
  success: CircleCheck,
}

/**
 * Banner untuk kondisi yang menetap di atas halaman atau form ("Payroll Desember belum
 * dikunci"). Hasil aksi singkat memakai toast. Warna selalu disertai ikon dan teks.
 * Error diumumkan langsung (`alert`), yang lain sopan (`status`).
 */
export function Banner({
  tone = 'info',
  title,
  children,
  action,
  onDismiss,
  className,
}: {
  readonly tone?: BannerTone
  readonly title?: string
  readonly children?: ReactNode
  /** Tombol atau tautan di sisi kanan, mis. "Hitung ulang". */
  readonly action?: ReactNode
  readonly onDismiss?: () => void
  readonly className?: string
}) {
  const Icon = toneIcon[tone]
  return (
    <div
      role={tone === 'error' ? 'alert' : 'status'}
      data-slot="banner"
      data-tone={tone}
      className={cn(
        'flex flex-wrap items-start gap-2.5 rounded-md border px-4 py-3 text-table',
        toneClass[tone],
        className,
      )}
    >
      <Icon aria-hidden="true" className="mt-px size-4 shrink-0" />
      <div className="flex min-w-0 flex-[1_1_220px] flex-col gap-0.5">
        {title ? <p className="font-semibold">{title}</p> : null}
        {children ? <div>{children}</div> : null}
      </div>
      {action ? <div className="flex shrink-0 items-center gap-2">{action}</div> : null}
      {onDismiss ? (
        <button
          type="button"
          onClick={onDismiss}
          aria-label="Tutup pemberitahuan"
          className="-m-1 flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-sm hover:bg-black/5"
        >
          <X aria-hidden="true" className="size-4" />
        </button>
      ) : null}
    </div>
  )
}
