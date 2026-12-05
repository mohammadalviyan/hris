import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { useForm } from 'react-hook-form'

import { verifySecondFactor } from './auth-api'
import { type AuthFailure, classifyAuthError, formatClock, isGeneralFailure } from './auth-errors'
import { AuthHeading, AuthLayout, Banner, SubmitButton, TextField } from './auth-ui'
import { linkClass } from './auth-ui-utils'
import { FailureBanner } from './failure-banner'
import { DEFAULT_AFTER_LOGIN } from './redirect'
import { recoveryCodeSchema, totpCodeSchema } from './schemas'
import { forgetSession } from './session'

type Mode = 'totp' | 'recovery'

const copy: Record<
  Mode,
  { label: string; hint: string; wrong: string; toggle: string; description: string }
> = {
  totp: {
    label: 'Kode verifikasi',
    hint: '6 digit, berganti setiap 30 detik.',
    wrong: 'Kode salah atau sudah kedaluwarsa. Cek jam di ponsel Anda lalu masukkan kode baru.',
    toggle: 'Pakai kode pemulihan',
    description:
      'Masukkan kode 6 digit dari aplikasi authenticator Anda. Langkah ini wajib untuk akun admin.',
  },
  recovery: {
    label: 'Kode pemulihan',
    hint: 'Salah satu dari 10 kode yang Anda simpan saat mengaktifkan 2FA. Setiap kode hanya berlaku sekali.',
    wrong: 'Kode pemulihan salah atau sudah dipakai. Coba kode lain.',
    toggle: 'Pakai kode dari aplikasi authenticator',
    description: 'Ponsel tidak tersedia? Masuk dengan salah satu kode pemulihan Anda.',
  },
}

export function SecondFactorPage({ next }: { readonly next?: string | undefined }) {
  const [mode, setMode] = useState<Mode>('totp')
  const [switched, setSwitched] = useState(false)
  return (
    <AuthLayout>
      <AuthHeading title="Verifikasi dua langkah" description={copy[mode].description} />
      <SecondFactorForm
        key={mode}
        mode={mode}
        next={next}
        autoFocus={switched}
        onToggle={() => {
          setSwitched(true)
          setMode((value) => (value === 'totp' ? 'recovery' : 'totp'))
        }}
      />
    </AuthLayout>
  )
}

interface CodeValues {
  code: string
}

function SecondFactorForm({
  mode,
  next,
  autoFocus,
  onToggle,
}: {
  readonly mode: Mode
  readonly next: string | undefined
  readonly autoFocus: boolean
  readonly onToggle: () => void
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [failure, setFailure] = useState<AuthFailure | null>(null)
  const bannerRef = useRef<HTMLDivElement>(null)
  const form = useForm<CodeValues, unknown, CodeValues>({
    resolver: zodResolver(mode === 'totp' ? totpCodeSchema : recoveryCodeSchema),
    defaultValues: { code: '' },
  })
  const mutation = useMutation({ mutationFn: verifySecondFactor })

  useEffect(() => {
    if (autoFocus) form.setFocus('code')
  }, [autoFocus, form])

  useEffect(() => {
    if (failure && failure.kind !== 'invalid_code') bannerRef.current?.focus()
  }, [failure])

  const submit = form.handleSubmit(async ({ code }) => {
    if (mutation.isPending) return
    setFailure(null)
    try {
      const step = await mutation.mutateAsync({ kind: mode, code })
      if (step === 'mfa_setup') {
        await navigate({ to: '/login/setup-2fa', search: next ? { next } : {} })
        return
      }
      forgetSession(queryClient)
      await navigate({ href: next ?? DEFAULT_AFTER_LOGIN, replace: true })
    } catch (error) {
      const result = classifyAuthError(error, 'second_factor')
      if (result.kind === 'invalid_code' || result.kind === 'validation') {
        form.setValue('code', '')
        form.setError('code', { message: copy[mode].wrong }, { shouldFocus: true })
        return
      }
      setFailure(result)
    }
  })

  const t = copy[mode]
  return (
    <>
      {failure && isGeneralFailure(failure) ? (
        <FailureBanner failure={failure} ref={bannerRef} onRetry={() => void submit()} />
      ) : null}
      {failure?.kind === 'locked' ? (
        <Banner tone="locked" ref={bannerRef}>
          <p>
            Akun dikunci sementara karena terlalu banyak kode salah.{' '}
            {failure.until
              ? `Coba lagi pukul ${formatClock(failure.until)}`
              : 'Coba lagi 15 menit lagi'}{' '}
            atau atur ulang password.
          </p>
          <Link to="/forgot-password" className={linkClass}>
            Atur ulang password
          </Link>
        </Banner>
      ) : null}
      <form noValidate onSubmit={(event) => void submit(event)} className="flex flex-col gap-4">
        {mode === 'totp' ? (
          <TextField
            label={t.label}
            hint={t.hint}
            inputMode="numeric"
            autoComplete="one-time-code"
            pattern="[0-9 ]*"
            className="h-12 text-center font-mono text-xl tracking-[0.4em]"
            error={form.formState.errors.code?.message}
            {...form.register('code')}
          />
        ) : (
          <TextField
            label={t.label}
            hint={t.hint}
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
            className="font-mono"
            error={form.formState.errors.code?.message}
            {...form.register('code')}
          />
        )}
        <SubmitButton pending={mutation.isPending} pendingLabel="Memeriksa kode…">
          Verifikasi kode
        </SubmitButton>
      </form>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <button type="button" onClick={onToggle} className={linkClass}>
          {t.toggle}
        </button>
        <Link to="/login" search={next ? { next } : {}} className={linkClass}>
          Kembali ke halaman masuk
        </Link>
      </div>
    </>
  )
}
