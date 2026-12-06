import { Check } from 'lucide-react'
import { Fragment } from 'react'

import { cn } from '@/lib/utils'

export interface Step {
  readonly id: string
  readonly label: string
}

/**
 * Stepper status (P02, K03, T04): tahap selesai (toska + centang), tahap aktif (cincin toska,
 * tebal, dijelaskan satu baris di bawah), tahap berikut (abu). Status tiap tahap juga ditulis
 * untuk pembaca layar, tidak hanya warna.
 */
export function Stepper({
  steps,
  current,
  description,
  label = 'Tahap',
  className,
}: {
  readonly steps: readonly Step[]
  /** Indeks tahap aktif (0 = pertama). `steps.length` berarti semua tahap selesai. */
  readonly current: number
  /** Penjelasan satu baris tahap aktif. */
  readonly description?: string
  readonly label?: string
  readonly className?: string
}) {
  return (
    <div className={cn('flex flex-col gap-2', className)} data-slot="stepper">
      <ol aria-label={label} className="flex flex-wrap items-center gap-x-2 gap-y-3">
        {steps.map((step, index) => {
          const state = index < current ? 'done' : index === current ? 'active' : 'next'
          return (
            <Fragment key={step.id}>
              {index > 0 ? (
                <li
                  aria-hidden="true"
                  className={cn(
                    'h-0.5 w-6 sm:w-10',
                    index <= current ? 'bg-brand-600' : 'bg-line-strong',
                  )}
                />
              ) : null}
              <li
                aria-current={state === 'active' ? 'step' : undefined}
                data-state={state}
                className={cn(
                  'flex items-center gap-2 text-table',
                  state === 'next' && 'text-ink-muted',
                  state === 'done' && 'text-ink',
                  state === 'active' && 'font-bold text-ink',
                )}
              >
                <span
                  aria-hidden="true"
                  className={cn(
                    'flex size-6 shrink-0 items-center justify-center rounded-full border text-caption font-bold',
                    state === 'done' && 'border-brand-600 bg-brand-600 text-white',
                    state === 'active' && 'border-2 border-brand-600 bg-surface text-brand-600',
                    state === 'next' && 'border-line-strong bg-surface text-ink-muted',
                  )}
                >
                  {state === 'done' ? <Check className="size-3.5" strokeWidth={3} /> : index + 1}
                </span>
                {step.label}
                <span className="sr-only">
                  {state === 'done'
                    ? '(selesai)'
                    : state === 'active'
                      ? '(tahap saat ini)'
                      : '(berikutnya)'}
                </span>
              </li>
            </Fragment>
          )
        })}
      </ol>
      {description ? <p className="text-caption text-ink-muted">{description}</p> : null}
    </div>
  )
}
