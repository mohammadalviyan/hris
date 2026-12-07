import { Link } from '@tanstack/react-router'
import { Pencil } from 'lucide-react'

import { Banner } from '@/components/banner'
import { Button } from '@/components/ui/button'

import type { EmployeeDetail } from '../detail/employee-api'
import { joinIndonesian } from '../detail/employee-labels'
import { SECTION_LABELS, SECTION_STEP } from './employee-form-save'
import { type FollowUp, setFollowUp, useFollowUp } from './follow-up-store'

/** Tombol Ubah di header K02 (pemegang `access.edit`: Super Admin, HR Admin dalam scope). */
export function EditEmployeeButton({ employee }: { readonly employee: EmployeeDetail }) {
  if (!employee.access.edit) return null
  return (
    <Button asChild variant="outline">
      <Link to="/karyawan/$employeeId/ubah" params={{ employeeId: employee.id }}>
        <Pencil aria-hidden="true" />
        Ubah
      </Link>
    </Button>
  )
}

/**
 * Banner K02 setelah K03 menyimpan: bagian yang belum tersimpan (dengan tombol "Lengkapi data" ke
 * langkahnya), pesan gaji untuk HR Admin, dan peringatan gaji. Hilang saat ditutup atau setelah
 * bagian itu tersimpan lewat form ubah.
 */
export function EmployeeFollowUpBanners({ employeeId }: { readonly employeeId: string }) {
  const followUp = useFollowUp(employeeId)
  if (!followUp) return null
  const update = (next: Partial<FollowUp>) => {
    setFollowUp(employeeId, { ...followUp, ...next })
  }
  const failures = followUp.failures
  const firstStep = Math.min(...failures.map((failure) => SECTION_STEP[failure.section]))

  return (
    <div className="flex flex-col gap-2" data-slot="employee-follow-up">
      {failures.length > 0 ? (
        <Banner
          tone="warning"
          title={`Karyawan tersimpan, tetapi ${joinIndonesian(
            failures.map((failure) => SECTION_LABELS[failure.section]),
          )} belum tersimpan`}
          action={
            <Button asChild size="sm" variant="outline">
              <Link
                to="/karyawan/$employeeId/ubah"
                params={{ employeeId }}
                search={{ langkah: firstStep }}
              >
                Lengkapi data
              </Link>
            </Button>
          }
          onDismiss={() => {
            update({ failures: [], values: null })
          }}
        >
          <ul className="list-disc pl-4">
            {failures.map((failure) => (
              <li key={failure.section}>
                <span className="font-semibold">
                  {capitalize(SECTION_LABELS[failure.section])}:
                </span>{' '}
                {failure.message}
              </li>
            ))}
          </ul>
          <p className="mt-1">
            Isian yang belum tersimpan sudah terisi di form Lengkapi data selama halaman ini belum
            dimuat ulang.
          </p>
        </Banner>
      ) : null}
      {followUp.salaryByPayroll ? (
        <Banner
          tone="info"
          title="Gaji belum diatur"
          onDismiss={() => {
            update({ salaryByPayroll: false })
          }}
        >
          Gaji diisi oleh Payroll Admin. Sampai gaji diatur, karyawan tidak ikut dihitung di
          payroll.
        </Banner>
      ) : null}
      {followUp.salaryWarnings.map((warning) => (
        <Banner
          key={warning.code}
          tone={warning.code === 'below_min_wage' ? 'warning' : 'info'}
          onDismiss={() => {
            update({ salaryWarnings: followUp.salaryWarnings.filter((item) => item !== warning) })
          }}
        >
          {warning.message}
        </Banner>
      ))}
    </div>
  )
}

function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}
