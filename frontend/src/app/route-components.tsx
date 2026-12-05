/** Komponen route yang membaca search param lalu meneruskannya ke halaman sebagai props. */
import { getRouteApi, useRouter } from '@tanstack/react-router'

import { LoginPage } from '@/features/auth/login-page'
import { ResetPasswordPage } from '@/features/auth/reset-password-page'
import { SecondFactorPage } from '@/features/auth/second-factor-page'
import { SessionErrorPage } from '@/features/auth/session-error-page'
import { TotpSetupPage } from '@/features/auth/totp-setup-page'

const loginApi = getRouteApi('/login')
const verifyApi = getRouteApi('/login/verify')
const setupApi = getRouteApi('/login/setup-2fa')
const resetApi = getRouteApi('/reset-password')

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
  const { token } = resetApi.useSearch()
  return <ResetPasswordPage token={token} />
}
