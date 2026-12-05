import { ApiError } from '@/api/client'

import { classifyAuthError, formatClock } from './auth-errors'
import { safeNext } from './redirect'
import { charLength, newPasswordSchema } from './schemas'

describe('safeNext', () => {
  it.each([
    ['/', '/'],
    ['/karyawan?status=aktif#atas', '/karyawan?status=aktif#atas'],
    ['/payroll/2026-12', '/payroll/2026-12'],
  ])('menerima path relatif %s', (value, expected) => {
    expect(safeNext(value)).toBe(expected)
  })

  it.each([
    'https://evil.example/',
    '//evil.example',
    '/\\evil.example',
    'javascript:alert(1)',
    'karyawan',
    '/masuk',
    '/masuk/verifikasi',
    '/atur-ulang-password?token=x',
    '/a\nb',
    '',
    42,
    undefined,
  ])('menolak %s', (value) => {
    expect(safeNext(value)).toBeUndefined()
  })
})

describe('newPasswordSchema', () => {
  const parse = (password: string, confirm = password, email?: string) =>
    newPasswordSchema(email).safeParse({ password, confirm })

  it('menerima 12 dan 128 karakter, menolak 11 dan 129', () => {
    expect(parse('a'.repeat(12)).success).toBe(true)
    expect(parse('a'.repeat(128)).success).toBe(true)
    expect(parse('a'.repeat(11)).success).toBe(false)
    expect(parse('a'.repeat(129)).success).toBe(false)
  })

  it('menghitung karakter Unicode, bukan unit UTF-16', () => {
    expect(charLength('😀'.repeat(12))).toBe(12)
    expect(parse('😀'.repeat(12)).success).toBe(true)
  })

  it('menolak password yang sama dengan email bila email diketahui', () => {
    const result = parse('Siti@Nusantara.co.id', undefined, 'siti@nusantara.co.id')
    expect(result.success).toBe(false)
    expect(result.error?.issues[0]?.message).toBe('Password tidak boleh sama dengan email.')
  })
})

describe('classifyAuthError', () => {
  const apiError = (status: number, type: string, extra: Record<string, unknown> = {}) =>
    new ApiError(status, { type: `urn:hris:problem:${type}`, title: type, status, ...extra })

  it('membedakan kegagalan per langkah', () => {
    expect(classifyAuthError(apiError(401, 'unauthorized'), 'login')).toEqual({
      kind: 'invalid_credentials',
    })
    expect(classifyAuthError(apiError(401, 'unauthorized'), 'second_factor')).toEqual({
      kind: 'session_expired',
    })
    expect(classifyAuthError(apiError(422, 'validation'), 'second_factor')).toEqual({
      kind: 'invalid_code',
    })
    expect(
      classifyAuthError(
        apiError(422, 'validation', {
          errors: [{ field: 'token', code: 'invalid_token', message: 'x' }],
        }),
        'reset',
      ),
    ).toEqual({ kind: 'invalid_token' })
    expect(classifyAuthError(apiError(409, 'conflict'), 'second_factor')).toEqual({
      kind: 'session_expired',
    })
    expect(classifyAuthError(new TypeError('Failed to fetch'), 'login')).toEqual({
      kind: 'network',
    })
    expect(classifyAuthError(apiError(500, 'internal', { request_id: 'r-1' }), 'login')).toEqual({
      kind: 'server',
      requestId: 'r-1',
    })
  })

  it('membaca waktu buka kunci dari locked_until', () => {
    const until = '2026-12-06T03:42:00Z'
    expect(
      classifyAuthError(apiError(423, 'account-locked', { locked_until: until }), 'login'),
    ).toEqual({
      kind: 'locked',
      until: new Date(until),
    })
  })
})

describe('formatClock', () => {
  it('memakai jam 24-jam dengan titik dua', () => {
    expect(formatClock(new Date(2026, 11, 6, 8, 5))).toMatch(/^08:05( WI(B|TA|T))?$/)
  })
})
