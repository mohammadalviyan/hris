/** Data contoh K01 untuk test (seed dev: PT Nusantara Teknologi). */
import { ENTITY_A } from '@/test/org-fixtures'

import type { EmployeeList, EmployeeListItem } from './employee-list-query'

export function employeeItem(overrides: Partial<EmployeeListItem> = {}): EmployeeListItem {
  return {
    id: 'e-0001',
    employee_number: '00001',
    full_name: 'Rizky Pratama',
    email: 'rizky.pratama@nusantara.co.id',
    photo_url: null,
    entity: { id: ENTITY_A, name: 'PT Nusantara Teknologi' },
    branch: { id: 'b-jkt', name: 'Jakarta (Kantor Pusat)' },
    department: { id: 'd-fin', name: 'Keuangan' },
    position: { id: 'p-1', name: 'Staf Keuangan' },
    contract_type: 'pkwtt',
    join_date: '2024-02-01',
    status: 'active',
    salary_status: null,
    ...overrides,
  }
}

export const rizky = employeeItem()
export const dewi = employeeItem({
  id: 'e-0002',
  employee_number: '00002',
  full_name: 'Dewi Lestari',
  email: 'dewi.lestari@nusantara.co.id',
  department: { id: 'd-ops', name: 'Operasional' },
  position: null,
  contract_type: 'pkwt',
  join_date: '2025-07-14',
})

export function page(
  items: readonly EmployeeListItem[],
  { nextCursor = null, total = items.length }: { nextCursor?: string | null; total?: number } = {},
): EmployeeList {
  return { items: [...items], next_cursor: nextCursor, total }
}

/** Sama dengan `page`, tetapi `salary_status` diisi seperti respons untuk Super Admin/Payroll. */
export function salaryPage(items: readonly EmployeeListItem[]): EmployeeList {
  return page(
    items.map((item, index) => ({ ...item, salary_status: index === 0 ? 'missing' : 'set' })),
  )
}
