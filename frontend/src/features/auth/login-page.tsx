import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { Controller, useForm } from 'react-hook-form'

import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'

import { login } from './auth-api'
import { type AuthFailure, classifyAuthError, formatClock, isGeneralFailure } from './auth-errors'
import { AuthHeading, AuthLayout, Banner, PasswordField, SubmitButton, TextField } from './auth-ui'
import { linkClass } from './auth-ui-utils'
import { FailureBanner } from './failure-banner'
import { DEFAULT_AFTER_LOGIN, type LoginNotice } from './redirect'
import { type LoginValues, loginSchema } from './schemas'
import { forgetSession, tenantQueryOptions } from './session'

const noticeText: Record<LoginNotice, string> = {
  'password-reset': 'Password diperbarui. Silakan masuk.',
  'password-set': 'Password dibuat. Silakan masuk.',
  'signed-out': 'Anda sudah keluar.',
}

type LockedFailure = Extract<AuthFailure, { kind: 'locked' }>

export function LoginPage({
  next,
  notice,
}: {
  readonly next?: string | undefined
  readonly notice?: LoginNotice | undefined
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [failure, setFailure] = useState<AuthFailure | null>(null)
  const bannerRef = useRef<HTMLDivElement>(null)
  const form = useForm<LoginValues>({
    resolver: zodResolver(loginSchema),
    defaultValues: { email: '', password: '', remember: false },
  })
  const mutation = useMutation({ mutationFn: login })
  const company = useQuery(tenantQueryOptions).data?.name

  useEffect(() => {
    if (failure && isGeneralFailure(failure)) bannerRef.current?.focus()
  }, [failure])

  const submit = form.handleSubmit(async (values) => {
    if (mutation.isPending) return
    setFailure(null)
    try {
      const step = await mutation.mutateAsync(values)
      const search = next ? { next } : {}
      if (step === 'mfa_verify') {
        await navigate({ to: '/masuk/verifikasi', search })
      } else if (step === 'mfa_setup') {
        await navigate({ to: '/masuk/aktifkan-2fa', search })
      } else {
        forgetSession(queryClient)
        await navigate({ href: next ?? DEFAULT_AFTER_LOGIN, replace: true })
      }
    } catch (error) {
      const result = classifyAuthError(error, 'login')
      if (result.kind === 'validation') {
        let focused = false
        for (const fieldError of result.fieldErrors) {
          if (fieldError.field === 'email' || fieldError.field === 'password') {
            form.setError(
              fieldError.field,
              { message: fieldError.message },
              { shouldFocus: !focused },
            )
            focused = true
          }
        }
        if (focused) return
        setFailure({ kind: 'server', requestId: undefined })
        return
      }
      if (result.kind === 'invalid_credentials') {
        form.resetField('password')
        form.setFocus('password')
      }
      setFailure(result)
    }
  })

  if (failure?.kind === 'locked') {
    return (
      <LockedNotice
        failure={failure}
        email={form.getValues('email')}
        company={company}
        onBack={() => {
          setFailure(null)
        }}
      />
    )
  }

  const errors = form.formState.errors
  const pending = mutation.isPending

  return (
    <AuthLayout company={company}>
      {notice && !failure ? <Banner tone="success">{noticeText[notice]}</Banner> : null}
      {failure?.kind === 'invalid_credentials' ? (
        <Banner tone="error">
          <p>Email atau password salah. Periksa kembali lalu coba lagi.</p>
        </Banner>
      ) : null}
      {failure && isGeneralFailure(failure) ? (
        <FailureBanner failure={failure} ref={bannerRef} onRetry={() => void submit()} />
      ) : null}
      <AuthHeading
        title="Masuk ke akun Anda"
        description="Gunakan email kerja dari perusahaan Anda."
      />
      <form noValidate onSubmit={(event) => void submit(event)} className="flex flex-col gap-4">
        <TextField
          label="Email kerja"
          type="email"
          autoComplete="username"
          inputMode="email"
          placeholder="nama@perusahaan.co.id"
          error={errors.email?.message}
          {...form.register('email')}
        />
        <PasswordField
          label="Password"
          autoComplete="current-password"
          error={errors.password?.message}
          {...form.register('password')}
        />
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Controller
              control={form.control}
              name="remember"
              render={({ field }) => (
                <Checkbox
                  id="login-remember"
                  ref={field.ref}
                  name={field.name}
                  checked={field.value}
                  onBlur={field.onBlur}
                  onCheckedChange={(checked) => {
                    field.onChange(checked === true)
                  }}
                  aria-describedby="login-remember-hint"
                />
              )}
            />
            <Label htmlFor="login-remember" className="text-sm font-normal">
              Ingat saya
            </Label>
          </div>
          <Link to="/lupa-password" className={linkClass}>
            Lupa password
          </Link>
        </div>
        <p id="login-remember-hint" className="-mt-2 text-caption text-ink-muted">
          Tetap masuk setelah browser ditutup. Jangan centang di komputer bersama.
        </p>
        <SubmitButton pending={pending} pendingLabel="Memeriksa akun…">
          Masuk
        </SubmitButton>
      </form>
    </AuthLayout>
  )
}

function LockedNotice({
  failure,
  email,
  company,
  onBack,
}: {
  readonly failure: LockedFailure
  readonly email: string
  readonly company: string | undefined
  readonly onBack: () => void
}) {
  const headingRef = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    headingRef.current?.focus()
  }, [])
  return (
    <AuthLayout company={company}>
      <Banner tone="locked">
        <p>Akun dikunci sementara setelah 5 kali gagal masuk.</p>
      </Banner>
      <h1 ref={headingRef} tabIndex={-1} className="text-xl font-semibold text-ink outline-none">
        Akun dikunci sementara
      </h1>
      <p className="text-[13px] leading-[1.45] text-ink-muted">
        Demi keamanan, akun {email || 'Anda'} dikunci selama 15 menit. Buka kunci dengan salah satu
        cara berikut:
      </p>
      <ol className="list-decimal pl-[18px] text-[13px] leading-relaxed text-ink">
        <li>
          {failure.until
            ? `Tunggu sampai pukul ${formatClock(failure.until)}, lalu coba masuk lagi.`
            : 'Tunggu 15 menit, lalu coba masuk lagi.'}
        </li>
        <li>Atur ulang password lewat email kerja Anda. Akun langsung terbuka setelahnya.</li>
      </ol>
      <Button asChild size="lg" className="w-full font-semibold">
        <Link to="/lupa-password">Atur ulang password</Link>
      </Button>
      <button type="button" onClick={onBack} className={`${linkClass} self-start`}>
        Kembali ke halaman masuk
      </button>
    </AuthLayout>
  )
}
