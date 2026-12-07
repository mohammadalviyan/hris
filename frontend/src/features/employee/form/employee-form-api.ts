/**
 * Panggilan tulis K03 (`docs/04-api.md#karyawan`). Baca data karyawan memakai `employeeClient`
 * dan query K02 (`../detail`), jadi kunci cache sama dan detail langsung segar setelah simpan.
 */
import { api, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'

type Schemas = components['schemas']

export type EmployeeCreate = Schemas['EmployeeCreate']
export type EmployeeUpdate = Schemas['EmployeeUpdate']
export type EmployeeJobCreate = Schemas['EmployeeJobCreate']
export type EmployeeContractCreate = Schemas['EmployeeContractCreate']
export type EmployeeTaxProfileSet = Schemas['EmployeeTaxProfileSet']
export type EmployeeBpjsSet = Schemas['EmployeeBpjsSet']
export type EmployeeBankAccountCreate = Schemas['EmployeeBankAccountCreate']
export type SalaryAssignmentCreate = Schemas['SalaryAssignmentCreate']
export type EmployeeListItem = Schemas['EmployeeListItem']

const byId = (id: string) => ({ params: { path: { id } } })

export const employeeFormClient = {
  create: (body: EmployeeCreate) => unwrap(api.POST('/api/v1/employees', { body })),
  update: (id: string, body: EmployeeUpdate) =>
    unwrap(api.PATCH('/api/v1/employees/{id}', { ...byId(id), body })),
  createJob: (id: string, body: EmployeeJobCreate) =>
    unwrap(api.POST('/api/v1/employees/{id}/jobs', { ...byId(id), body })),
  createContract: (id: string, body: EmployeeContractCreate) =>
    unwrap(api.POST('/api/v1/employees/{id}/contracts', { ...byId(id), body })),
  setTaxProfile: (id: string, body: EmployeeTaxProfileSet) =>
    unwrap(api.PUT('/api/v1/employees/{id}/tax-profile', { ...byId(id), body })),
  setBpjs: (id: string, body: EmployeeBpjsSet) =>
    unwrap(api.PUT('/api/v1/employees/{id}/bpjs', { ...byId(id), body })),
  createBankAccount: (id: string, body: EmployeeBankAccountCreate) =>
    unwrap(api.POST('/api/v1/employees/{id}/bank-accounts', { ...byId(id), body })),
  createSalary: (id: string, body: SalaryAssignmentCreate) =>
    unwrap(api.POST('/api/v1/employees/{id}/salary', { ...byId(id), body })),
  /** Cari calon atasan: karyawan aktif dalam jangkauan, 10 teratas. */
  searchManagers: async (q: string, signal: AbortSignal) =>
    (
      await unwrap(
        api.GET('/api/v1/employees', {
          params: { query: { q, status: 'active', limit: 10 } },
          signal,
        }),
      )
    ).items,
}
