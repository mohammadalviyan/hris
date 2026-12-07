/**
 * Hasil simpan K03 yang perlu ditindaklanjuti di K02: bagian yang gagal tersimpan setelah
 * karyawan dibuat, pesan "Gaji diisi oleh Payroll Admin", dan peringatan gaji. Disimpan di memori
 * tab ini saja (bukan Web Storage, karena memuat isian sensitif): isian yang gagal ikut tersimpan
 * agar tombol "Lengkapi data" membuka form ubah yang sudah terisi.
 */
import { useSyncExternalStore } from 'react'

import type { EmployeeWarning } from '../detail/employee-api'
import type { EmployeeFormValues } from './employee-form-values'
import type { SectionId } from './employee-form-save'

export interface FollowUpFailure {
  readonly section: SectionId
  readonly message: string
}

export interface FollowUp {
  readonly failures: readonly FollowUpFailure[]
  /** HR Admin menyimpan tanpa gaji: gaji diisi oleh Payroll Admin. */
  readonly salaryByPayroll: boolean
  readonly salaryWarnings: readonly EmployeeWarning[]
  /** Isian form saat disimpan, untuk mengisi ulang bagian yang gagal. */
  readonly values: EmployeeFormValues | null
}

const entries = new Map<string, FollowUp>()
const listeners = new Set<() => void>()

function emit() {
  for (const listener of listeners) listener()
}

export function setFollowUp(employeeId: string, followUp: FollowUp): void {
  if (
    followUp.failures.length === 0 &&
    !followUp.salaryByPayroll &&
    followUp.salaryWarnings.length === 0
  ) {
    entries.delete(employeeId)
  } else {
    entries.set(employeeId, followUp)
  }
  emit()
}

export function getFollowUp(employeeId: string): FollowUp | undefined {
  return entries.get(employeeId)
}

export function clearFollowUp(employeeId: string): void {
  if (entries.delete(employeeId)) emit()
}

/** Untuk test. */
export function clearAllFollowUps(): void {
  entries.clear()
  emit()
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => {
    listeners.delete(listener)
  }
}

export function useFollowUp(employeeId: string): FollowUp | undefined {
  return useSyncExternalStore(subscribe, () => entries.get(employeeId))
}
