import { createContext, useContext } from 'react'

export type ToastTone = 'success' | 'error' | 'info'

export interface ToastOptions {
  readonly message: string
  readonly tone?: ToastTone
  /** Aksi pada toast, biasanya Urungkan. Label bawaan "Urungkan". */
  readonly action?: { readonly label?: string; readonly onAction: () => void }
  /** Lama tampil dalam milidetik. Bawaan 6 detik, 10 detik bila ada aksi. */
  readonly duration?: number
}

export interface ToastApi {
  /** Tampilkan toast; mengembalikan id untuk `dismiss`. */
  readonly show: (options: ToastOptions) => string
  readonly dismiss: (id: string) => void
}

export const ToastContext = createContext<ToastApi | null>(null)

/**
 * Toast hasil aksi singkat ("Cuti diajukan"), dengan Urungkan bila aksinya bisa dibatalkan.
 * Kondisi yang menetap memakai `Banner`, bukan toast.
 */
export function useToast(): ToastApi {
  const api = useContext(ToastContext)
  if (!api) throw new Error('useToast harus dipakai di dalam ToastProvider')
  return api
}
