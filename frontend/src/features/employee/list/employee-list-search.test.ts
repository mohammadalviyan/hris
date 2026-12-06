import { employeeListAccess } from './employee-list-access'
import { sortingToSort, sortToSorting, validateEmployeeListSearch } from './employee-list-search'
import { hrAdmin, manager, payrollAdmin, superAdmin } from '@/test/roles'

describe('validateEmployeeListSearch', () => {
  it('menyimpan param yang valid dan merapikan teks', () => {
    expect(
      validateEmployeeListSearch({
        q: '  Rizky ',
        department_id: 'd-fin',
        contract_type: 'probation',
        status: 'inactive',
        salary_status: 'missing',
        sort: '-branch',
      }),
    ).toMatchObject({
      q: 'Rizky',
      department_id: 'd-fin',
      contract_type: 'probation',
      status: 'inactive',
      salary_status: 'missing',
      sort: '-branch',
    })
  })

  it('mengosongkan nilai tidak valid dan sort bawaan', () => {
    const result = validateEmployeeListSearch({
      q: '   ',
      contract_type: 'magang',
      status: 'ACTIVE',
      salary_status: true,
      sort: 'full_name',
    })
    expect(Object.values(result).every((value) => value === undefined)).toBe(true)
    expect(validateEmployeeListSearch({ sort: '-gaji' }).sort).toBeUndefined()
  })

  it('memotong pencarian yang terlalu panjang', () => {
    expect(validateEmployeeListSearch({ q: 'a'.repeat(300) }).q).toHaveLength(100)
  })
})

describe('sort ↔ DataTable', () => {
  it('menerjemahkan dua arah', () => {
    expect(sortToSorting(undefined)).toEqual([{ id: 'full_name', desc: false }])
    expect(sortToSorting('-join_date')).toEqual([{ id: 'join_date', desc: true }])
    expect(sortingToSort([{ id: 'join_date', desc: true }])).toBe('-join_date')
    expect(sortingToSort([{ id: 'full_name', desc: false }])).toBeUndefined()
    expect(sortingToSort([])).toBeUndefined()
    expect(sortingToSort([{ id: 'salary_status', desc: false }])).toBeUndefined()
  })
})

describe('employeeListAccess', () => {
  it('mengikuti matriks RBAC per peran', () => {
    expect(employeeListAccess(superAdmin)).toEqual({
      canCreate: true,
      canViewSalary: true,
      canFilterOrg: true,
      teamOnly: false,
    })
    expect(employeeListAccess(hrAdmin)).toMatchObject({ canCreate: true, canViewSalary: false })
    expect(employeeListAccess(payrollAdmin)).toMatchObject({
      canCreate: false,
      canViewSalary: true,
    })
    expect(employeeListAccess(manager)).toEqual({
      canCreate: false,
      canViewSalary: false,
      canFilterOrg: false,
      teamOnly: true,
    })
  })
})
