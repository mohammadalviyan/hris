import type * as React from 'react'

import { cn } from '@/lib/utils'

function Input({ className, type, ...props }: React.ComponentProps<'input'>) {
  return (
    <input
      type={type}
      data-slot="input"
      className={cn(
        'h-10 w-full min-w-0 rounded-md border border-input bg-surface px-3 text-sm text-ink transition-colors outline-none placeholder:text-ink-faint',
        'aria-invalid:border-2 aria-invalid:border-status-merah-fg',
        className,
      )}
      {...props}
    />
  )
}

export { Input }
