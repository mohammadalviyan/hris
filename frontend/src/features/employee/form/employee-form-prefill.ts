/**
 * Nilai awal mode ubah dari endpoint detail K02. Nilai sensitif tidak pernah diisi: NIK, NPWP,
 * dan nomor rekening hanya tampil ter-mask di keterangan field; isian kosong berarti tidak
 * diubah. Kontrak, rekening, dan gaji selalu kosong karena mengisinya berarti menambah baris baru.
 */
import type { EmployeeBpjs, EmployeeDetail, EmployeeTaxProfileState } from '../detail/employee-api'
import type { SectionId } from './employee-form-save'
import { emptyEmployeeValues, type EmployeeFormValues } from './employee-form-values'
import type { FollowUp } from './follow-up-store'

const text = (value: string | null | undefined) => value ?? ''

export function editValues(
  employee: EmployeeDetail,
  tax: EmployeeTaxProfileState,
  bpjs: EmployeeBpjs,
): EmployeeFormValues {
  const values = emptyEmployeeValues()
  const job = employee.current_job
  return {
    ...values,
    full_name: employee.full_name,
    employee_number: employee.employee_number,
    nik: '',
    email: employee.email,
    phone: text(employee.phone),
    birth_place: text(employee.birth_place),
    birth_date: text(employee.birth_date),
    gender: employee.gender ?? '',
    religion: employee.religion ?? '',
    marital_status: employee.marital_status ?? '',
    address: text(employee.address),
    join_date: employee.join_date,
    job: job
      ? {
          effective_from: '',
          entity_id: job.entity.id,
          branch_id: job.branch.id,
          department_id: job.department?.id ?? '',
          position_id: job.position?.id ?? '',
          grade_id: job.grade?.id ?? '',
          manager_employee_id: job.manager?.id ?? '',
          manager_label: job.manager
            ? `${job.manager.full_name} · ${job.manager.employee_number}`
            : '',
          work_pattern: job.work_pattern,
        }
      : { ...values.job, work_pattern: '' },
    tax_profile: {
      ...values.tax_profile,
      ptkp_status: tax.current?.ptkp_status ?? '',
    },
    bpjs: {
      bpjs_tk_number: text(bpjs.bpjs_tk_number),
      bpjs_kes_number: text(bpjs.bpjs_kes_number),
      jp_enrolled: bpjs.jp_enrolled,
      extra_family_count: String(bpjs.extra_family_count),
    },
  }
}

/**
 * Isi ulang bagian yang gagal tersimpan saat menambah karyawan (dari memori tab), di atas nilai
 * dari API, agar "Lengkapi data" tidak meminta mengetik ulang.
 */
export function withUnsavedSections(
  base: EmployeeFormValues,
  followUp: FollowUp | undefined,
): EmployeeFormValues {
  const unsaved = followUp?.values
  if (!unsaved || followUp.failures.length === 0) return base
  const failed = new Set<SectionId>(followUp.failures.map((failure) => failure.section))
  const next = structuredClone(base)
  if (failed.has('tax_profile')) {
    next.tax_profile = { ...unsaved.tax_profile, effective_from: unsaved.join_date }
  }
  if (failed.has('bpjs')) next.bpjs = { ...unsaved.bpjs }
  if (failed.has('bank_account')) next.bank_account = { ...unsaved.bank_account }
  if (failed.has('salary')) next.salary = { ...unsaved.salary }
  return next
}
