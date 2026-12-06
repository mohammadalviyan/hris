import { Building2, ChevronDown, RotateCw } from 'lucide-react'
import { Fragment } from 'react'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'

import {
  ALL_ENTITIES_LABEL,
  decodeSelection,
  encodeSelection,
  selectionLabel,
  type WorkContextOptions,
  type WorkContextSelection,
} from './work-context'
import { useWorkContext } from './work-context-state'

export interface WorkContextPickerViewProps {
  readonly options: WorkContextOptions
  readonly selection: WorkContextSelection
  readonly onSelect: (selection: WorkContextSelection) => void
  readonly status: 'pending' | 'error' | 'success'
  readonly onRetry?: () => void
  readonly className?: string
}

/** Tampilan pemilih entitas/cabang, tanpa state (dipakai header dan galeri komponen). */
export function WorkContextPickerView({
  options,
  selection,
  onSelect,
  status,
  onRetry,
  className,
}: WorkContextPickerViewProps) {
  const label = selectionLabel(selection, options)
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="outline"
          className={cn('max-w-full min-w-0 justify-start gap-2 px-3', className)}
          aria-busy={status === 'pending' || undefined}
        >
          <Building2 aria-hidden="true" className="text-ink-muted" />
          <span className="sr-only">Tampilkan data untuk: </span>
          <span className="truncate">{label}</span>
          <ChevronDown aria-hidden="true" className="ml-auto text-ink-muted" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-72 max-w-[calc(100vw-2rem)]">
        <DropdownMenuLabel>Tampilkan data untuk</DropdownMenuLabel>
        <DropdownMenuRadioGroup
          value={encodeSelection(selection)}
          onValueChange={(value) => {
            onSelect(decodeSelection(value, options))
          }}
        >
          <DropdownMenuRadioItem value="all">{ALL_ENTITIES_LABEL}</DropdownMenuRadioItem>
          {options.entities.map((entity) => (
            <Fragment key={entity.id}>
              <DropdownMenuSeparator />
              <DropdownMenuLabel className="text-ink">{entity.name}</DropdownMenuLabel>
              {entity.selectable ? (
                <DropdownMenuRadioItem value={`entity:${entity.id}`} className="pl-5">
                  Semua cabang
                </DropdownMenuRadioItem>
              ) : null}
              {entity.branches.map((branch) => (
                <DropdownMenuRadioItem
                  key={branch.id}
                  value={`branch:${branch.id}`}
                  className="pl-5"
                >
                  {branch.name}
                </DropdownMenuRadioItem>
              ))}
            </Fragment>
          ))}
        </DropdownMenuRadioGroup>
        {status === 'pending' ? (
          <p className="px-2.5 py-1.5 text-caption text-ink-muted">Memuat daftar entitas…</p>
        ) : null}
        {status === 'error' ? (
          <>
            <DropdownMenuSeparator />
            <p role="alert" className="px-2.5 py-1.5 text-caption text-status-merah-fg">
              Daftar entitas dan cabang belum dapat dimuat.
            </p>
            {onRetry ? (
              <DropdownMenuItem
                onSelect={(event) => {
                  event.preventDefault()
                  onRetry()
                }}
              >
                <RotateCw aria-hidden="true" />
                Muat ulang daftar
              </DropdownMenuItem>
            ) : null}
          </>
        ) : null}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/** Pemilih di header AppShell; tidak dirender untuk pengguna tanpa peran admin. */
export function WorkContextPicker({ className }: { readonly className?: string }) {
  const context = useWorkContext()
  if (!context.enabled) return null
  return (
    <WorkContextPickerView
      options={context.options}
      selection={context.selection}
      onSelect={context.setSelection}
      status={context.status}
      onRetry={context.retry}
      {...(className ? { className } : {})}
    />
  )
}
