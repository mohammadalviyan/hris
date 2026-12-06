import { ApiError } from '@/api/client'
import { employee, hrAdminWithoutScope, superAdmin } from '@/test/roles'

import { AccessDeniedError, isForbiddenError } from './forbidden'
import { hasMenu, isScopeMissing, type Me, navigationFor } from './menu'

describe('navigationFor', () => {
  it('mengikuti urutan dari server dan melewati kode yang belum dikenal', () => {
    const me = {
      ...employee,
      menu: [
        { code: 'reports', group: 'work' },
        { code: 'my_profile', group: 'me' },
        { code: 'future_menu', group: 'work' },
        { code: 'home', group: 'me' },
        { code: 'employees', group: 'work' },
      ],
    } as unknown as Me

    expect(navigationFor(me)).toEqual([
      {
        group: 'me',
        label: 'Saya',
        items: [
          { code: 'my_profile', label: 'Profil saya', to: '/saya/profil' },
          { code: 'home', label: 'Beranda', to: '/' },
        ],
      },
      {
        group: 'work',
        label: 'Area kerja',
        items: [
          { code: 'reports', label: 'Laporan', to: '/laporan' },
          { code: 'employees', label: 'Karyawan', to: '/karyawan' },
        ],
      },
    ])
  })

  it('tanpa pengguna atau tanpa menu → tidak ada grup', () => {
    expect(navigationFor(null)).toEqual([])
    expect(navigationFor({ ...employee, menu: [] })).toEqual([])
  })
})

describe('hasMenu', () => {
  it('hanya kode yang ada di me.menu', () => {
    expect(hasMenu(employee, 'organization')).toBe(true)
    expect(hasMenu(employee, 'payroll')).toBe(false)
  })
})

describe('isScopeMissing', () => {
  it('Super Admin tidak pernah, walau daftar lingkup kosong', () => {
    expect(
      isScopeMissing({
        ...superAdmin,
        scope: { all: false, entity_ids: [], branch_ids: [], department_ids: [] },
      }),
    ).toBe(false)
  })

  it('cabang atau departemen saja sudah cukup sebagai lingkup', () => {
    expect(isScopeMissing(hrAdminWithoutScope)).toBe(true)
    expect(
      isScopeMissing({
        ...hrAdminWithoutScope,
        scope: { ...hrAdminWithoutScope.scope, branch_ids: ['b1'] },
      }),
    ).toBe(false)
    expect(
      isScopeMissing({
        ...hrAdminWithoutScope,
        scope: { ...hrAdminWithoutScope.scope, department_ids: ['d1'] },
      }),
    ).toBe(false)
    expect(
      isScopeMissing({
        ...hrAdminWithoutScope,
        scope: { ...hrAdminWithoutScope.scope, all: true },
      }),
    ).toBe(false)
  })
})

describe('isForbiddenError', () => {
  const problem = (type: string) => ({ type, title: type, status: 403 })

  it('guard route dan 403 forbidden', () => {
    expect(isForbiddenError(new AccessDeniedError('payroll'))).toBe(true)
    expect(isForbiddenError(new ApiError(403, problem('urn:hris:problem:forbidden')))).toBe(true)
  })

  it('bukan 403 csrf atau status lain', () => {
    expect(isForbiddenError(new ApiError(403, problem('urn:hris:problem:csrf')))).toBe(false)
    expect(isForbiddenError(new ApiError(401, undefined))).toBe(false)
    expect(isForbiddenError(new Error('x'))).toBe(false)
  })
})
