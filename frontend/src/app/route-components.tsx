/** Komponen route yang membaca search param lalu meneruskannya ke halaman sebagai props. */
import { getRouteApi, useLocation, useRouter } from '@tanstack/react-router'

import { LoginPage } from '@/features/auth/login-page'
import { ResetPasswordPage } from '@/features/auth/reset-password-page'
import { SecondFactorPage } from '@/features/auth/second-factor-page'
import { SessionErrorPage } from '@/features/auth/session-error-page'
import { TotpSetupPage } from '@/features/auth/totp-setup-page'

const loginApi = getRouteApi('/masuk')
const verifyApi = getRouteApi('/masuk/verifikasi')
const setupApi = getRouteApi('/masuk/aktifkan-2fa')

/** Token dari fragment `#token=...` tautan email; kosong bila tidak ada. */
function useFragmentToken(): string | undefined {
  const hash = useLocation({ select: (location) => location.hash })
  const token = new URLSearchParams(hash.replace(/^#/, '')).get('token')
  return token ?? undefined
}

export function RouteError({ error }: { readonly error: unknown }) {
  const router = useRouter()
  return <SessionErrorPage error={error} onRetry={() => void router.invalidate()} />
}

export function LoginRoute() {
  const { next, notice } = loginApi.useSearch()
  return <LoginPage next={next} notice={notice} />
}

export function VerifyRoute() {
  const { next } = verifyApi.useSearch()
  return <SecondFactorPage next={next} />
}

export function SetupRoute() {
  const { next } = setupApi.useSearch()
  return <TotpSetupPage next={next} />
}

export function ResetRoute() {
  return <ResetPasswordPage variant="reset" token={useFragmentToken()} />
}

export function InviteRoute() {
  return <ResetPasswordPage variant="invite" token={useFragmentToken()} />
}
