import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { useForm } from 'react-hook-form'

import { requestPasswordReset } from './auth-api'
import { classifyAuthError, type GeneralFailure, isGeneralFailure } from './auth-errors'
import { AuthHeading, AuthLayout, Banner, SubmitButton, TextField } from './auth-ui'
import { linkClass } from './auth-ui-utils'
import { FailureBanner } from './failure-banner'
import { type ForgotPasswordValues, forgotPasswordSchema } from './schemas'

/** A02 langkah 1. Hasilnya sama untuk email terdaftar maupun tidak (docs/06-modules.md, Auth). */
export function ForgotPasswordPage() {
  const [sent, setSent] = useState(false)
  const [failure, setFailure] = useState<GeneralFailure | null>(null)
  const bannerRef = useRef<HTMLDivElement>(null)
  const sentRef = useRef<HTMLDivElement>(null)
  const form = useForm<ForgotPasswordValues>({
    resolver: zodResolver(forgotPasswordSchema),
    defaultValues: { email: '' },
  })
  const mutation = useMutation({ mutationFn: requestPasswordReset })

  useEffect(() => {
    if (failure) bannerRef.current?.focus()
  }, [failure])
  useEffect(() => {
    if (sent) sentRef.current?.focus()
  }, [sent])

  const submit = form.handleSubmit(async ({ email }) => {
    if (mutation.isPending) return
    setFailure(null)
    try {
      await mutation.mutateAsync(email)
      setSent(true)
    } catch (error) {
      const result = classifyAuthError(error, 'other')
      if (result.kind === 'validation') {
        const emailError = result.fieldErrors.find((fieldError) => fieldError.field === 'email')
        if (emailError) {
          form.setError('email', { message: emailError.message }, { shouldFocus: true })
          return
        }
      }
      setFailure(isGeneralFailure(result) ? result : { kind: 'server', requestId: undefined })
    }
  })

  if (sent) {
    return (
      <AuthLayout>
        <AuthHeading title="Periksa email Anda" />
        <Banner tone="success" ref={sentRef}>
          <p>Bila email terdaftar, tautan dikirim. Tautan berlaku 30 menit.</p>
        </Banner>
        <p className="text-[13px] leading-[1.45] text-ink-muted">
          Tidak menerima email dalam beberapa menit? Periksa folder spam, atau minta tautan lagi.
        </p>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <button
            type="button"
            className={linkClass}
            onClick={() => {
              setSent(false)
            }}
          >
            Minta tautan lagi
          </button>
          <Link to="/login" className={linkClass}>
            Kembali ke halaman masuk
          </Link>
        </div>
      </AuthLayout>
    )
  }

  return (
    <AuthLayout>
      {failure ? (
        <FailureBanner failure={failure} ref={bannerRef} onRetry={() => void submit()} />
      ) : null}
      <AuthHeading
        title="Atur ulang password"
        description="Masukkan email kerja Anda. Kami kirim tautan untuk membuat password baru."
      />
      <form noValidate onSubmit={(event) => void submit(event)} className="flex flex-col gap-4">
        <TextField
          label="Email kerja"
          type="email"
          autoComplete="username"
          inputMode="email"
          placeholder="nama@perusahaan.co.id"
          error={form.formState.errors.email?.message}
          {...form.register('email')}
        />
        <SubmitButton pending={mutation.isPending} pendingLabel="Mengirim tautan…">
          Kirim tautan
        </SubmitButton>
      </form>
      <Link to="/login" className={`${linkClass} self-start`}>
        Kembali ke halaman masuk
      </Link>
    </AuthLayout>
  )
}
