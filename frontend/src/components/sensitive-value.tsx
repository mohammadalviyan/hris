import { Eye, EyeOff, LoaderCircle } from 'lucide-react'
import { useState } from 'react'

import { describeError } from '@/lib/errors'
import { cn } from '@/lib/utils'

/** Tampilan bawaan nilai yang tidak boleh dibuka sama sekali (mis. gaji untuk HR Admin). */
export const HIDDEN_VALUE = '••••••'

type State =
  | { readonly kind: 'masked' }
  | { readonly kind: 'loading' }
  | { readonly kind: 'revealed'; readonly value: string }
  | { readonly kind: 'error'; readonly message: string }

/**
 * Nilai sensitif (NIK, NPWP, rekening, gaji): ter-mask secara default (docs/06-modules.md#rbac).
 *
 * - `masked`: nilai ter-mask dari API (`3174••••••••0012`). Tanpa `onReveal`, tidak ada tombol
 *   (peran tanpa hak `reveal`).
 * - `onReveal`: memanggil endpoint `reveal` (tercatat di log audit) dan mengembalikan nilai asli.
 *   Nilai hanya disimpan di state komponen dan hilang saat disembunyikan atau halaman ditutup.
 *   Untuk nilai yang sudah dimuat tapi disembunyikan demi privasi layar (slip gaji),
 *   `onReveal={() => Promise.resolve(value)}`.
 */
export function SensitiveValue({
  label,
  masked,
  onReveal,
  revealLabel = 'Tampilkan',
  className,
}: {
  /** Nama field untuk pembaca layar, mis. "NIK". */
  readonly label: string
  readonly masked: string
  readonly onReveal?: () => Promise<string>
  readonly revealLabel?: string
  readonly className?: string
}) {
  const [state, setState] = useState<State>({ kind: 'masked' })

  const reveal = async () => {
    if (!onReveal || state.kind === 'loading') return
    setState({ kind: 'loading' })
    try {
      setState({ kind: 'revealed', value: await onReveal() })
    } catch (error) {
      setState({ kind: 'error', message: describeError(error).message })
    }
  }

  const shown = state.kind === 'revealed' ? state.value : masked
  return (
    <span
      data-slot="sensitive-value"
      className={cn('inline-flex flex-wrap items-center gap-x-2 gap-y-1', className)}
    >
      <span className="tabular-nums">
        {state.kind === 'revealed' ? null : (
          <span className="sr-only">{label} disembunyikan: </span>
        )}
        <span aria-hidden={state.kind === 'revealed' ? undefined : true}>{shown}</span>
      </span>
      {onReveal ? (
        state.kind === 'revealed' ? (
          <button
            type="button"
            className={buttonClass}
            aria-label={`Sembunyikan ${label}`}
            onClick={() => {
              setState({ kind: 'masked' })
            }}
          >
            <EyeOff aria-hidden="true" className="size-3.5" />
            Sembunyikan
          </button>
        ) : (
          <button
            type="button"
            className={buttonClass}
            aria-label={`${revealLabel} ${label}`}
            aria-busy={state.kind === 'loading' || undefined}
            onClick={() => void reveal()}
          >
            {state.kind === 'loading' ? (
              <LoaderCircle aria-hidden="true" className="size-3.5 motion-safe:animate-spin" />
            ) : (
              <Eye aria-hidden="true" className="size-3.5" />
            )}
            {revealLabel}
          </button>
        )
      ) : null}
      {state.kind === 'error' ? (
        <span role="alert" className="text-caption font-medium text-status-merah-fg">
          {label} belum dapat ditampilkan. {state.message}
        </span>
      ) : null}
    </span>
  )
}

const buttonClass =
  'inline-flex cursor-pointer items-center gap-1 rounded-sm text-caption font-semibold text-brand-600 underline underline-offset-2 hover:text-brand-700'
