/**
 * Potongan UI halaman A01/A02 (di luar app shell). Komponen bersama baru dibangun di HRIS-006;
 * sampai saat itu halaman auth memakai komponen kecil ini dengan token dari docs/design.
 */
import { CircleAlert, CircleCheck, Eye, EyeOff, Info, LoaderCircle, Lock } from 'lucide-react'
import { type ComponentProps, type ReactNode, type Ref, useId, useState } from 'react'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { cn } from '@/lib/utils'

import { describedBy } from './auth-ui-utils'

export function AuthLayout({
  children,
  company,
}: {
  readonly children: ReactNode
  /** Nama perusahaan dari subdomain (A01); kosong di halaman yang tidak memuatnya. */
  readonly company?: string | undefined
}) {
  return (
    <main className="flex min-h-dvh flex-col items-center justify-center gap-5 bg-surface-page px-4 py-10">
      <div className="flex w-full max-w-[400px] flex-col gap-[18px] rounded-lg border border-line bg-surface p-7 shadow-card">
        <div className="flex items-center gap-2.5">
          <span aria-hidden="true" className="size-8 rounded-[7px] bg-brand-600" />
          <div className="flex min-w-0 flex-col">
            <span className="text-title-2 font-bold text-ink">HRIS</span>
            {company ? (
              <span className="truncate text-caption text-ink-muted">{company}</span>
            ) : null}
          </div>
        </div>
        {children}
      </div>
      <p className="text-caption text-ink-muted">
        Butuh bantuan masuk? Hubungi HR perusahaan Anda.
      </p>
    </main>
  )
}

export function AuthHeading({
  title,
  description,
}: {
  readonly title: string
  readonly description?: ReactNode
}) {
  return (
    <div className="flex flex-col gap-1">
      <h1 className="text-xl font-semibold text-ink">{title}</h1>
      {description ? (
        <p className="text-[13px] leading-[1.45] text-ink-muted">{description}</p>
      ) : null}
    </div>
  )
}

type BannerTone = 'error' | 'success' | 'info' | 'locked'

const bannerTone: Record<BannerTone, string> = {
  error: 'border-status-merah-fg/40 bg-status-merah-bg text-status-merah-fg',
  locked: 'border-status-merah-fg/40 bg-status-merah-bg text-status-merah-fg',
  success: 'border-status-hijau-fg/30 bg-status-hijau-bg text-status-hijau-fg',
  info: 'border-status-kuning-line bg-status-kuning-bg text-status-kuning-fg',
}

const bannerIcon: Record<BannerTone, typeof CircleAlert> = {
  error: CircleAlert,
  locked: Lock,
  success: CircleCheck,
  info: Info,
}

/** Banner di atas form. Error diumumkan langsung (`alert`), sukses dan info sopan (`status`). */
export function Banner({
  tone,
  children,
  action,
  ref,
}: {
  readonly tone: BannerTone
  readonly children: ReactNode
  readonly action?: ReactNode
  readonly ref?: Ref<HTMLDivElement> | undefined
}) {
  const Icon = bannerIcon[tone]
  return (
    <div
      ref={ref}
      tabIndex={-1}
      role={tone === 'error' || tone === 'locked' ? 'alert' : 'status'}
      className={cn(
        'flex flex-wrap items-start gap-2.5 rounded-md border px-3.5 py-3 text-[13px] leading-5 outline-none',
        bannerTone[tone],
      )}
    >
      <Icon aria-hidden="true" className="mt-0.5 size-4 shrink-0" />
      <div className="flex min-w-0 flex-[1_1_200px] flex-col gap-1">{children}</div>
      {action}
    </div>
  )
}

export function FieldError({
  id,
  message,
}: {
  readonly id: string
  readonly message?: string | undefined
}) {
  if (!message) return null
  return (
    <p id={id} className="flex items-start gap-1 text-caption font-medium text-status-merah-fg">
      <CircleAlert aria-hidden="true" className="mt-px size-3.5 shrink-0" />
      {message}
    </p>
  )
}

export function FieldHint({ id, children }: { readonly id: string; readonly children: ReactNode }) {
  return (
    <div id={id} className="text-caption text-ink-muted">
      {children}
    </div>
  )
}

interface TextFieldProps extends ComponentProps<'input'> {
  readonly label: string
  readonly error?: string | undefined
  readonly hint?: ReactNode
}

/** Label di atas, keterangan dan error di bawah field (docs/09-ui-spec.md, Form). */
export function TextField({ label, error, hint, id, className, ...props }: TextFieldProps) {
  const fallbackId = useId()
  const inputId = id ?? fallbackId
  const hintId = `${inputId}-hint`
  const errorId = `${inputId}-error`
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={inputId}>{label}</Label>
      <Input
        id={inputId}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy(hint !== undefined && hintId, error && errorId)}
        className={className}
        {...props}
      />
      <FieldError id={errorId} message={error} />
      {hint !== undefined ? <FieldHint id={hintId}>{hint}</FieldHint> : null}
    </div>
  )
}

/** Field password dengan tombol Tampilkan/Sembunyikan. */
export function PasswordField({ label, error, hint, id, ...props }: TextFieldProps) {
  const fallbackId = useId()
  const inputId = id ?? fallbackId
  const hintId = `${inputId}-hint`
  const errorId = `${inputId}-error`
  const [visible, setVisible] = useState(false)
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={inputId}>{label}</Label>
      <div className="relative">
        <Input
          id={inputId}
          type={visible ? 'text' : 'password'}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy(hint !== undefined && hintId, error && errorId)}
          className="pr-32"
          autoCapitalize="none"
          spellCheck={false}
          {...props}
        />
        <button
          type="button"
          aria-controls={inputId}
          aria-pressed={visible}
          onClick={() => {
            setVisible((value) => !value)
          }}
          className="absolute inset-y-0 right-0 inline-flex items-center gap-1 rounded-r-md px-3 text-[13px] text-ink hover:bg-surface-page"
        >
          {visible ? (
            <EyeOff aria-hidden="true" className="size-3.5" />
          ) : (
            <Eye aria-hidden="true" className="size-3.5" />
          )}
          {visible ? 'Sembunyikan' : 'Tampilkan'}
          <span className="sr-only"> password</span>
        </button>
      </div>
      <FieldError id={errorId} message={error} />
      {hint !== undefined ? <FieldHint id={hintId}>{hint}</FieldHint> : null}
    </div>
  )
}

/**
 * Tombol kirim form. Saat request berjalan tombol tetap aktif (tidak `disabled`) agar fokus
 * dan pembaca layar tidak kehilangan tombol; form mengabaikan klik ganda selama pending.
 */
export function SubmitButton({
  pending,
  pendingLabel,
  children,
  className,
  ...props
}: ComponentProps<typeof Button> & {
  readonly pending: boolean
  readonly pendingLabel: string
}) {
  return (
    <Button
      type="submit"
      size="lg"
      aria-busy={pending || undefined}
      className={cn('w-full font-semibold', className)}
      {...props}
    >
      {pending ? <LoaderCircle aria-hidden="true" className="animate-spin" /> : null}
      {pending ? pendingLabel : children}
    </Button>
  )
}
