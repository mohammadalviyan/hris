import type * as React from 'react'
import { cva, type VariantProps } from 'class-variance-authority'
import { cn } from '@/lib/utils'
import { Slot } from 'radix-ui'

/**
 * Tombol (design system `hr-btn`). Ukuran mengikuti token kontrol: `sm` 32px (baris tabel,
 * toolbar padat), `default` 40px, `lg` 48px (tombol utama di 375 px dan Clock-in).
 * Label tombol = kata kerja + objek ("Ajukan cuti"), tidak pernah "OK" atau "Ya".
 */
const buttonVariants = cva(
  "inline-flex shrink-0 cursor-pointer items-center justify-center gap-2 rounded-md text-sm font-semibold whitespace-nowrap transition-colors outline-none disabled:pointer-events-none disabled:opacity-50 aria-busy:cursor-progress [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*='size-'])]:size-4",
  {
    variants: {
      variant: {
        default: 'border border-brand-600 bg-brand-600 text-white hover:bg-brand-700',
        destructive:
          'border border-status-merah-solid bg-status-merah-solid text-white hover:bg-status-merah-fg',
        outline: 'border border-line-strong bg-surface text-ink hover:bg-surface-page',
        secondary: 'border border-line-strong bg-surface text-ink hover:bg-surface-page',
        ghost: 'text-ink hover:bg-surface-page',
        link: 'text-brand-600 underline underline-offset-2 hover:text-brand-700',
      },
      size: {
        default: 'h-control-md px-4 has-[>svg]:px-3.5',
        sm: 'h-control-sm gap-1.5 px-3 text-table has-[>svg]:px-2.5',
        lg: 'h-control-lg px-5 text-base',
        icon: 'size-control-md',
        'icon-sm': 'size-control-sm',
        'icon-lg': 'size-control-lg',
      },
    },
    defaultVariants: {
      variant: 'default',
      size: 'default',
    },
  },
)

function Button({
  className,
  variant = 'default',
  size = 'default',
  asChild = false,
  type,
  ...props
}: React.ComponentProps<'button'> &
  VariantProps<typeof buttonVariants> & {
    asChild?: boolean
  }) {
  const Comp = asChild ? Slot.Root : 'button'

  return (
    <Comp
      data-slot="button"
      data-variant={variant}
      data-size={size}
      // Bawaan `button` agar tombol di dalam form tidak mengirim form tanpa sengaja.
      type={asChild ? type : (type ?? 'button')}
      className={cn(buttonVariants({ variant, size, className }))}
      {...props}
    />
  )
}

export { Button, buttonVariants }
