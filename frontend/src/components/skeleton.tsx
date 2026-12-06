import type { ComponentProps, ReactNode } from 'react'

import { cn } from '@/lib/utils'

/** Balok kerangka loading. Dekoratif; umumkan status lewat `LoadingRegion`. */
export function Skeleton({ className, ...props }: ComponentProps<'div'>) {
  return (
    <div
      aria-hidden="true"
      data-slot="skeleton"
      className={cn('rounded-sm bg-status-abu-bg motion-safe:animate-pulse', className)}
      {...props}
    />
  )
}

/**
 * Wadah kerangka loading: pembaca layar mendengar `label` sekali, bukan setiap balok.
 * Contoh: `<LoadingRegion label="Memuat daftar karyawan"><Skeleton className="h-4 w-40" /></LoadingRegion>`.
 */
export function LoadingRegion({
  label = 'Memuat data',
  children,
  className,
}: {
  readonly label?: string
  readonly children: ReactNode
  readonly className?: string
}) {
  return (
    <div role="status" aria-busy="true" className={className}>
      <span className="sr-only">{label}</span>
      {children}
    </div>
  )
}

/** Kerangka teks beberapa baris, mis. isi kartu atau panel. */
export function SkeletonText({ lines = 3, className }: { lines?: number; className?: string }) {
  return (
    <div className={cn('flex flex-col gap-2', className)}>
      {Array.from({ length: lines }, (_, index) => (
        <Skeleton key={index} className={cn('h-4', index === lines - 1 ? 'w-2/3' : 'w-full')} />
      ))}
    </div>
  )
}
