import { CircleAlert, CircleCheck, Info, X } from 'lucide-react'
import { type ReactNode, useCallback, useEffect, useMemo, useRef, useState } from 'react'

import { cn } from '@/lib/utils'

import { type ToastApi, ToastContext, type ToastOptions, type ToastTone } from './toast-context'

interface ToastEntry extends ToastOptions {
  readonly id: string
}

const MAX_VISIBLE = 3

/**
 * Penyedia toast untuk seluruh aplikasi (dipasang di `App`). Wilayah live selalu ada di DOM agar
 * pembaca layar mengumumkan toast baru; toast berhenti menghitung mundur saat disorot atau
 * difokus, sehingga Urungkan tetap sempat ditekan.
 */
export function ToastProvider({ children }: { readonly children: ReactNode }) {
  const [toasts, setToasts] = useState<readonly ToastEntry[]>([])
  const counter = useRef(0)

  const dismiss = useCallback((id: string) => {
    setToasts((current) => current.filter((toast) => toast.id !== id))
  }, [])

  const show = useCallback((options: ToastOptions) => {
    counter.current += 1
    const id = `toast-${counter.current}`
    setToasts((current) => [...current, { ...options, id }].slice(-MAX_VISIBLE))
    return id
  }, [])

  const api = useMemo<ToastApi>(() => ({ show, dismiss }), [show, dismiss])

  return (
    <ToastContext value={api}>
      {children}
      <section
        aria-label="Notifikasi"
        className="pointer-events-none fixed inset-x-0 bottom-0 z-[60] flex justify-center p-4 sm:justify-end"
      >
        <ol aria-live="polite" className="flex w-full max-w-sm flex-col gap-2">
          {toasts.map((toast) => (
            <ToastItem key={toast.id} toast={toast} onDismiss={dismiss} />
          ))}
        </ol>
      </section>
    </ToastContext>
  )
}

const toneIcon: Record<ToastTone, typeof Info> = {
  success: CircleCheck,
  error: CircleAlert,
  info: Info,
}

function ToastItem({
  toast,
  onDismiss,
}: {
  readonly toast: ToastEntry
  readonly onDismiss: (id: string) => void
}) {
  const [paused, setPaused] = useState(false)
  const tone = toast.tone ?? 'success'
  const Icon = toneIcon[tone]
  const duration = toast.duration ?? (toast.action ? 10_000 : 6_000)

  useEffect(() => {
    if (paused) return
    const timer = setTimeout(() => {
      onDismiss(toast.id)
    }, duration)
    return () => {
      clearTimeout(timer)
    }
  }, [paused, duration, onDismiss, toast.id])

  return (
    <li
      role={tone === 'error' ? 'alert' : 'status'}
      data-slot="toast"
      data-tone={tone}
      onMouseEnter={() => {
        setPaused(true)
      }}
      onMouseLeave={() => {
        setPaused(false)
      }}
      onFocus={() => {
        setPaused(true)
      }}
      onBlur={() => {
        setPaused(false)
      }}
      className="pointer-events-auto flex items-center gap-3 rounded-md bg-ink px-4 py-3 text-table text-white shadow-dialog motion-safe:animate-in motion-safe:fade-in-0 motion-safe:slide-in-from-bottom-2"
    >
      <Icon
        aria-hidden="true"
        className={cn('size-4 shrink-0', tone === 'error' ? 'text-status-merah-bg' : 'text-white')}
      />
      <p className="min-w-0 flex-1">{toast.message}</p>
      {toast.action ? (
        <button
          type="button"
          className="cursor-pointer font-bold underline underline-offset-2"
          onClick={() => {
            toast.action?.onAction()
            onDismiss(toast.id)
          }}
        >
          {toast.action.label ?? 'Urungkan'}
        </button>
      ) : null}
      <button
        type="button"
        aria-label="Tutup notifikasi"
        className="-m-1 flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-sm hover:bg-white/10"
        onClick={() => {
          onDismiss(toast.id)
        }}
      >
        <X aria-hidden="true" className="size-4" />
      </button>
    </li>
  )
}
