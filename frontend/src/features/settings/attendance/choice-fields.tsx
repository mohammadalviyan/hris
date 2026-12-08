/**
 * Checkbox untuk form Pengaturan: satu pilihan ya/tidak dan kelompok hari kerja. Checkbox (bukan
 * toggle) karena efeknya baru berlaku setelah form disimpan.
 */
import { type ReactNode, useContext, useEffect } from 'react'
import { type FieldPath, type FieldValues, useController } from 'react-hook-form'

import { FormMetaContext, useFormFieldIds } from '@/components/form/form-context'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/utils'

import { WEEKDAYS, type Weekday } from './schedule-format'

function useRegisterLabel(name: string, label: string) {
  const meta = useContext(FormMetaContext)
  useEffect(() => {
    meta?.labels.set(name, label)
  }, [meta, name, label])
}

function joinIds(...ids: (string | false | undefined)[]): string | undefined {
  const value = ids.filter(Boolean).join(' ')
  return value === '' ? undefined : value
}

export function CheckboxField<TValues extends FieldValues>({
  name,
  label,
  hint,
  children,
  className,
}: {
  readonly name: FieldPath<TValues>
  readonly label: string
  readonly hint?: ReactNode
  /** Isi tambahan di bawah keterangan, mis. peringatan dengan tautan. */
  readonly children?: ReactNode
  readonly className?: string
}) {
  const {
    field: { ref, value, onChange, onBlur },
  } = useController<TValues>({ name })
  const ids = useFormFieldIds<TValues>(name)
  useRegisterLabel(name, label)
  return (
    <div className={cn('flex flex-col gap-1', className)} data-slot="form-field">
      <div className="flex items-start gap-2.5">
        <Checkbox
          id={ids.id}
          ref={ref}
          checked={value === true}
          onCheckedChange={(checked) => {
            onChange(checked === true)
          }}
          onBlur={onBlur}
          aria-describedby={joinIds(Boolean(hint) && ids.hintId, Boolean(ids.error) && ids.errorId)}
          aria-invalid={ids.error ? true : undefined}
          className="mt-0.5"
        />
        <Label htmlFor={ids.id} className="font-normal">
          {label}
        </Label>
      </div>
      {hint ? (
        <p id={ids.hintId} className="pl-6.5 text-caption text-ink-muted">
          {hint}
        </p>
      ) : null}
      {ids.error ? (
        <p id={ids.errorId} className="pl-6.5 text-caption font-medium text-status-merah-fg">
          {ids.error}
        </p>
      ) : null}
      {children ? <div className="pl-6.5">{children}</div> : null}
    </div>
  )
}

const PRESETS: readonly { readonly label: string; readonly days: readonly Weekday[] }[] = [
  { label: 'Senin–Jumat', days: [1, 2, 3, 4, 5] },
  { label: 'Senin–Sabtu', days: [1, 2, 3, 4, 5, 6] },
]

/** Hari kerja Senin–Minggu sebagai kelompok checkbox, dengan pintasan Senin–Jumat/Sabtu. */
export function WeekdaysField<TValues extends FieldValues>({
  name,
  label,
}: {
  readonly name: FieldPath<TValues>
  readonly label: string
}) {
  const {
    field: { ref, value, onChange, onBlur },
  } = useController<TValues>({ name })
  const ids = useFormFieldIds<TValues>(name)
  useRegisterLabel(name, label)
  const selected = new Set<number>(Array.isArray(value) ? (value as number[]) : [])
  const setDays = (days: Iterable<number>) => {
    onChange([...days].sort((a, b) => a - b))
  }

  return (
    <fieldset
      className="flex min-w-0 flex-col gap-2"
      data-slot="form-field"
      aria-describedby={ids.error ? ids.errorId : undefined}
      aria-invalid={ids.error ? true : undefined}
    >
      <legend className="mb-1 text-label text-ink">
        {label}
        <span className="ml-1 font-normal text-ink-muted">(wajib)</span>
      </legend>
      <div className="flex flex-wrap gap-x-4 gap-y-2">
        {WEEKDAYS.map((day, index) => {
          const id = index === 0 ? ids.id : `${ids.id}-${day.value}`
          return (
            <div key={day.value} className="flex items-center gap-2">
              <Checkbox
                id={id}
                ref={index === 0 ? ref : undefined}
                checked={selected.has(day.value)}
                onCheckedChange={(checked) => {
                  const next = new Set(selected)
                  if (checked === true) next.add(day.value)
                  else next.delete(day.value)
                  setDays(next)
                }}
                onBlur={onBlur}
                aria-invalid={ids.error ? true : undefined}
              />
              <Label htmlFor={id} className="font-normal">
                {day.long}
              </Label>
            </div>
          )
        })}
      </div>
      <div className="flex flex-wrap items-center gap-1">
        <span className="text-caption text-ink-muted">Pilih cepat:</span>
        {PRESETS.map((preset) => (
          <Button
            key={preset.label}
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => {
              setDays(preset.days)
            }}
          >
            {preset.label}
          </Button>
        ))}
      </div>
      {ids.error ? (
        <p id={ids.errorId} className="text-caption font-medium text-status-merah-fg">
          {ids.error}
        </p>
      ) : null}
    </fieldset>
  )
}
