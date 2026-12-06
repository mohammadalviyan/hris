import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useEffect, useMemo, useRef, useState } from 'react'
import { type FieldErrors, useForm } from 'react-hook-form'

import { Button } from '@/components/ui/button'

import { resetPassword } from './auth-api'
import { classifyAuthError, type GeneralFailure, isGeneralFailure } from './auth-errors'
import { AuthHeading, AuthLayout, Banner, PasswordField, SubmitButton } from './auth-ui'
import { linkClass } from './auth-ui-utils'
import { FailureBanner } from './failure-banner'
import { type NewPasswordValues, newPasswordSchema, PASSWORD_MAX, PASSWORD_MIN } from './schemas'
import { forgetSession } from './session'

const fieldLabels: Record<keyof NewPasswordValues, string> = {
  password: 'Password baru',
  confirm: 'Ulangi password',
}

export type PasswordLinkVariant = 'reset' | 'invite'

const variantCopy: Record<
  PasswordLinkVariant,
  {
    title: string
    description: string
    invalidTitle: string
    invalidText: string
    notice: 'password-reset' | 'password-set'
  }
> = {
  reset: {
    title: 'Buat password baru',
    description: 'Setelah disimpan, semua sesi lain akun Anda diakhiri.',
    invalidTitle: 'Tautan tidak berlaku lagi',
    invalidText:
      'Tautan atur ulang password sudah kedaluwarsa atau sudah dipakai. Setiap tautan hanya berlaku 30 menit dan sekali pakai.',
    notice: 'password-reset',
  },
  invite: {
    title: 'Buat password akun Anda',
    description: 'Anda diundang ke HRIS perusahaan. Buat password untuk mulai masuk.',
    invalidTitle: 'Tautan undangan tidak berlaku lagi',
    invalidText:
      'Tautan undangan sudah kedaluwarsa atau sudah dipakai. Setiap undangan berlaku 7 hari dan sekali pakai. Minta HR atau Super Admin perusahaan mengirim undangan baru, atau minta tautan atur ulang password bila akun Anda sudah aktif.',
    notice: 'password-set',
  },
}

/**
 * A02 langkah 2, dibuka dari tautan email `/atur-ulang-password#token=...`. Tautan undangan
 * (`/undangan#token=...`) memakai form dan endpoint yang sama.
 */
export function ResetPasswordPage({
  token,
  variant,
}: {
  readonly token?: string | undefined
  readonly variant: PasswordLinkVariant
}) {
  const [tokenInvalid, setTokenInvalid] = useState(!token)
  if (!token || tokenInvalid) {
    return <InvalidLink variant={variant} />
  }
  return (
    <ResetPasswordForm
      token={token}
      variant={variant}
      onTokenInvalid={() => {
        setTokenInvalid(true)
      }}
    />
  )
}

function InvalidLink({ variant }: { readonly variant: PasswordLinkVariant }) {
  const t = variantCopy[variant]
  const headingRef = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    headingRef.current?.focus()
  }, [])
  return (
    <AuthLayout>
      <h1 ref={headingRef} tabIndex={-1} className="text-xl font-semibold text-ink outline-none">
        {t.invalidTitle}
      </h1>
      <p className="text-[13px] leading-[1.45] text-ink-muted">{t.invalidText}</p>
      <Button asChild size="lg" className="w-full font-semibold">
        <Link to="/lupa-password">Minta tautan baru</Link>
      </Button>
      <Link to="/masuk" className={`${linkClass} self-start`}>
        Kembali ke halaman masuk
      </Link>
    </AuthLayout>
  )
}

function ResetPasswordForm({
  token,
  variant,
  onTokenInvalid,
}: {
  readonly token: string
  readonly variant: PasswordLinkVariant
  readonly onTokenInvalid: () => void
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [failure, setFailure] = useState<GeneralFailure | null>(null)
  const [summary, setSummary] = useState<FieldErrors<NewPasswordValues> | null>(null)
  const bannerRef = useRef<HTMLDivElement>(null)
  // Email pemilik tautan tidak diketahui halaman ini; aturan "tidak sama dengan email"
  // diperiksa server dan dikembalikan sebagai error field `password`.
  const schema = useMemo(() => newPasswordSchema(), [])
  const form = useForm<NewPasswordValues>({
    resolver: zodResolver(schema),
    defaultValues: { password: '', confirm: '' },
  })
  const mutation = useMutation({ mutationFn: resetPassword })

  useEffect(() => {
    if (failure) bannerRef.current?.focus()
  }, [failure])

  const submit = form.handleSubmit(
    async ({ password }) => {
      if (mutation.isPending) return
      setFailure(null)
      setSummary(null)
      try {
        await mutation.mutateAsync({ token, password })
        forgetSession(queryClient)
        await navigate({
          to: '/masuk',
          search: { notice: variantCopy[variant].notice },
          replace: true,
        })
      } catch (error) {
        const result = classifyAuthError(error, 'reset')
        if (result.kind === 'invalid_token') {
          onTokenInvalid()
          return
        }
        if (result.kind === 'validation') {
          const errors: FieldErrors<NewPasswordValues> = {}
          for (const fieldError of result.fieldErrors) {
            if (fieldError.field === 'password') {
              errors.password = { type: fieldError.code, message: fieldError.message }
              form.setError('password', { message: fieldError.message }, { shouldFocus: true })
            }
          }
          if (errors.password) {
            setSummary(errors)
            return
          }
        }
        setFailure(isGeneralFailure(result) ? result : { kind: 'server', requestId: undefined })
      }
    },
    (errors) => {
      setFailure(null)
      setSummary(errors)
    },
  )

  const errors = form.formState.errors
  const summaryItems = summary
    ? (Object.keys(fieldLabels) as (keyof NewPasswordValues)[]).filter((name) => errors[name])
    : []

  return (
    <AuthLayout>
      {failure ? (
        <FailureBanner failure={failure} ref={bannerRef} onRetry={() => void submit()} />
      ) : null}
      {summaryItems.length > 0 ? (
        <Banner tone="error">
          <p>Password belum bisa disimpan. Perbaiki isian berikut:</p>
          <ul className="list-disc pl-4">
            {summaryItems.map((name) => (
              <li key={name}>
                {fieldLabels[name]}: {errors[name]?.message}
              </li>
            ))}
          </ul>
        </Banner>
      ) : null}
      <AuthHeading
        title={variantCopy[variant].title}
        description={variantCopy[variant].description}
      />
      <form noValidate onSubmit={(event) => void submit(event)} className="flex flex-col gap-4">
        {/* Bantu pengelola password mengaitkan password baru dengan akun yang benar. */}
        <input type="text" name="username" autoComplete="username" hidden readOnly />
        <PasswordField
          label={fieldLabels.password}
          autoComplete="new-password"
          error={errors.password?.message}
          hint={
            <ul className="list-disc pl-4">
              <li>
                Minimal {PASSWORD_MIN} karakter, maksimal {PASSWORD_MAX} karakter
              </li>
              <li>Tidak sama dengan email</li>
            </ul>
          }
          {...form.register('password')}
        />
        <PasswordField
          label={fieldLabels.confirm}
          autoComplete="new-password"
          error={errors.confirm?.message}
          {...form.register('confirm')}
        />
        <SubmitButton pending={mutation.isPending} pendingLabel="Menyimpan password…">
          Simpan password
        </SubmitButton>
      </form>
    </AuthLayout>
  )
}
