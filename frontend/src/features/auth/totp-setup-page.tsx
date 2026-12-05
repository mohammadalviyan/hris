import { zodResolver } from '@hookform/resolvers/zod'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { Copy, Download } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useForm } from 'react-hook-form'

import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Label } from '@/components/ui/label'

import { enableTotp, startTotpSetup, type TotpSetup } from './auth-api'
import { type AuthFailure, classifyAuthError, isGeneralFailure } from './auth-errors'
import { AuthHeading, AuthLayout, FieldError, SubmitButton, TextField } from './auth-ui'
import { FailureBanner } from './failure-banner'
import { DEFAULT_AFTER_LOGIN } from './redirect'
import { type TotpCodeValues, totpCodeSchema } from './schemas'
import { authKeys, forgetSession } from './session'

const RECOVERY_FILE_NAME = 'hris-kode-pemulihan.txt'

/**
 * Setup 2FA wajib untuk peran admin sebelum masuk app shell (A01). Kode pemulihan hanya ada di
 * state komponen ini: tidak disimpan di cache query, URL, atau storage, jadi tidak tampil lagi
 * setelah halaman ditinggalkan atau dimuat ulang.
 */
export function TotpSetupPage({ next }: { readonly next?: string | undefined }) {
  const [recoveryCodes, setRecoveryCodes] = useState<readonly string[] | null>(null)
  return (
    <AuthLayout>
      {recoveryCodes ? (
        <RecoveryCodesStep codes={recoveryCodes} next={next} />
      ) : (
        <ScanStep onEnabled={setRecoveryCodes} />
      )}
    </AuthLayout>
  )
}

function ScanStep({ onEnabled }: { readonly onEnabled: (codes: readonly string[]) => void }) {
  // POST /2fa/setup membuat rahasia baru; query (bukan mutation) agar tidak dipanggil ulang
  // saat render ulang, dan staleTime tak hingga agar QR tidak berganti diam-diam.
  const setup = useQuery({
    queryKey: authKeys.totpSetup,
    queryFn: startTotpSetup,
    staleTime: Infinity,
    retry: false,
  })

  return (
    <>
      <AuthHeading
        title="Aktifkan verifikasi dua langkah"
        description="Akun admin wajib memakai verifikasi dua langkah sebelum masuk ke aplikasi."
      />
      {setup.isPending ? (
        <div aria-busy="true" className="flex flex-col items-center gap-3">
          <p role="status" className="self-start text-sm text-ink-muted">
            Menyiapkan kode QR…
          </p>
          <div className="size-44 animate-pulse rounded-md bg-surface-page" />
          <div className="h-4 w-2/3 animate-pulse rounded bg-surface-page" />
        </div>
      ) : setup.isError ? (
        <SetupError error={setup.error} onRetry={() => void setup.refetch()} />
      ) : (
        <ScanInstructions setup={setup.data} onEnabled={onEnabled} />
      )}
    </>
  )
}

function SetupError({ error, onRetry }: { readonly error: unknown; readonly onRetry: () => void }) {
  const failure = classifyAuthError(error, 'other')
  return (
    <FailureBanner
      failure={isGeneralFailure(failure) ? failure : { kind: 'server', requestId: undefined }}
      onRetry={onRetry}
    />
  )
}

/** Kunci dikelompokkan per 4 karakter agar mudah diketik ulang. */
function groupSecret(secret: string): string {
  return secret.replace(/\s+/g, '').replace(/(.{4})(?=.)/g, '$1 ')
}

function ScanInstructions({
  setup,
  onEnabled,
}: {
  readonly setup: TotpSetup
  readonly onEnabled: (codes: readonly string[]) => void
}) {
  const [failure, setFailure] = useState<AuthFailure | null>(null)
  const [copied, setCopied] = useState<'ok' | 'failed' | null>(null)
  const bannerRef = useRef<HTMLDivElement>(null)
  const form = useForm<TotpCodeValues, unknown, { code: string }>({
    resolver: zodResolver(totpCodeSchema),
    defaultValues: { code: '' },
  })
  const mutation = useMutation({ mutationFn: enableTotp, gcTime: 0 })

  useEffect(() => {
    if (failure) bannerRef.current?.focus()
  }, [failure])

  const submit = form.handleSubmit(async ({ code }) => {
    if (mutation.isPending) return
    setFailure(null)
    try {
      onEnabled(await mutation.mutateAsync(code))
    } catch (error) {
      const result = classifyAuthError(error, 'second_factor')
      if (result.kind === 'invalid_code' || result.kind === 'validation') {
        form.setValue('code', '')
        form.setError(
          'code',
          { message: 'Kode salah. Pastikan jam ponsel Anda tepat lalu masukkan kode terbaru.' },
          { shouldFocus: true },
        )
        return
      }
      setFailure(result)
    }
  })

  const copySecret = async () => {
    try {
      await navigator.clipboard.writeText(setup.secret)
      setCopied('ok')
    } catch {
      setCopied('failed')
    }
  }

  return (
    <>
      {failure && isGeneralFailure(failure) ? (
        <FailureBanner failure={failure} ref={bannerRef} onRetry={() => void submit()} />
      ) : null}
      {failure && !isGeneralFailure(failure) ? (
        <FailureBanner
          failure={{ kind: 'server', requestId: undefined }}
          ref={bannerRef}
          onRetry={() => void submit()}
        />
      ) : null}
      <ol className="flex list-decimal flex-col gap-4 pl-[18px] text-sm text-ink marker:font-semibold">
        <li>
          Buka aplikasi authenticator di ponsel Anda, misalnya Google Authenticator atau Microsoft
          Authenticator.
        </li>
        <li className="flex flex-col gap-3">
          <span>Pindai kode QR berikut dengan aplikasi tersebut.</span>
          <img
            src={setup.qrImageSrc}
            alt="Kode QR untuk menambahkan akun ini ke aplikasi authenticator"
            width={176}
            height={176}
            className="size-44 self-center rounded-md border border-line bg-white p-2"
          />
          <div className="flex flex-col gap-1.5">
            <span className="text-[13px] text-ink-muted">
              Tidak bisa memindai? Masukkan kunci ini secara manual:
            </span>
            <div className="flex flex-wrap items-center gap-2">
              <code
                aria-label="Kunci rahasia"
                className="rounded-md bg-surface-page px-2.5 py-1.5 font-mono text-sm break-all text-ink"
              >
                {groupSecret(setup.secret)}
              </code>
              <Button type="button" variant="outline" size="sm" onClick={() => void copySecret()}>
                <Copy aria-hidden="true" />
                Salin kunci
              </Button>
            </div>
            <p role="status" className="text-caption text-ink-muted">
              {copied === 'ok' ? 'Kunci disalin.' : null}
              {copied === 'failed'
                ? 'Tidak bisa menyalin otomatis. Pilih teks kunci lalu salin manual.'
                : null}
            </p>
          </div>
        </li>
        <li className="flex flex-col gap-3">
          <span>Masukkan kode 6 digit yang muncul di aplikasi.</span>
          <form noValidate onSubmit={(event) => void submit(event)} className="flex flex-col gap-4">
            <TextField
              label="Kode verifikasi"
              inputMode="numeric"
              autoComplete="one-time-code"
              pattern="[0-9 ]*"
              className="h-12 text-center font-mono text-xl tracking-[0.4em]"
              error={form.formState.errors.code?.message}
              {...form.register('code')}
            />
            <SubmitButton pending={mutation.isPending} pendingLabel="Memeriksa kode…">
              Aktifkan verifikasi dua langkah
            </SubmitButton>
          </form>
        </li>
      </ol>
    </>
  )
}

function RecoveryCodesStep({
  codes,
  next,
}: {
  readonly codes: readonly string[]
  readonly next: string | undefined
}) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const headingRef = useRef<HTMLHeadingElement>(null)
  const checkboxRef = useRef<HTMLButtonElement>(null)
  const [saved, setSaved] = useState(false)
  const [showError, setShowError] = useState(false)
  const [notice, setNotice] = useState<string | null>(null)
  const text = codes.join('\n')

  useEffect(() => {
    headingRef.current?.focus()
  }, [])

  const copyCodes = async () => {
    try {
      await navigator.clipboard.writeText(text)
      setNotice(`${codes.length} kode pemulihan disalin.`)
    } catch {
      setNotice('Tidak bisa menyalin otomatis. Pilih teks kode lalu salin manual.')
    }
  }

  const downloadCodes = () => {
    const url = URL.createObjectURL(new Blob([`${text}\n`], { type: 'text/plain;charset=utf-8' }))
    const link = document.createElement('a')
    link.href = url
    link.download = RECOVERY_FILE_NAME
    link.click()
    URL.revokeObjectURL(url)
    setNotice(`Kode pemulihan diunduh sebagai ${RECOVERY_FILE_NAME}.`)
  }

  const finish = async () => {
    if (!saved) {
      setShowError(true)
      checkboxRef.current?.focus()
      return
    }
    forgetSession(queryClient)
    await navigate({ href: next ?? DEFAULT_AFTER_LOGIN, replace: true })
  }

  return (
    <>
      <div className="flex flex-col gap-1">
        <h1 ref={headingRef} tabIndex={-1} className="text-xl font-semibold text-ink outline-none">
          Simpan kode pemulihan
        </h1>
        <p className="text-[13px] leading-[1.45] text-ink-muted">
          Verifikasi dua langkah sudah aktif. Pakai salah satu kode ini untuk masuk bila ponsel Anda
          hilang. Setiap kode hanya berlaku sekali, dan daftar ini hanya tampil sekarang.
        </p>
      </div>
      <ol
        aria-label="Kode pemulihan"
        className="grid grid-cols-2 gap-x-4 gap-y-1.5 rounded-md border border-line bg-surface-page p-4 font-mono text-sm text-ink"
      >
        {codes.map((code) => (
          <li key={code}>{code}</li>
        ))}
      </ol>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="outline" onClick={() => void copyCodes()}>
          <Copy aria-hidden="true" />
          Salin kode
        </Button>
        <Button type="button" variant="outline" onClick={downloadCodes}>
          <Download aria-hidden="true" />
          Unduh kode
        </Button>
      </div>
      <p role="status" className="text-caption text-ink-muted empty:hidden">
        {notice}
      </p>
      <div className="flex flex-col gap-1.5">
        <div className="flex items-start gap-2">
          <Checkbox
            id="recovery-saved"
            ref={checkboxRef}
            checked={saved}
            aria-invalid={showError && !saved ? true : undefined}
            aria-describedby={showError && !saved ? 'recovery-saved-error' : undefined}
            onCheckedChange={(checked) => {
              setSaved(checked === true)
            }}
            className="mt-0.5"
          />
          <Label htmlFor="recovery-saved" className="text-sm font-normal">
            Saya sudah menyimpan kode pemulihan
          </Label>
        </div>
        <FieldError
          id="recovery-saved-error"
          message={
            showError && !saved
              ? 'Centang setelah Anda menyimpan kode pemulihan di tempat yang aman.'
              : undefined
          }
        />
      </div>
      <Button size="lg" className="w-full font-semibold" onClick={() => void finish()}>
        Lanjut ke aplikasi
      </Button>
    </>
  )
}
