import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Plus } from 'lucide-react'
import { useState } from 'react'
import { useWatch } from 'react-hook-form'
import { z } from 'zod'

import { Banner } from '@/components/banner'
import { TextareaField, TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { useToast } from '@/components/toast-context'
import { Button } from '@/components/ui/button'
import { formatDate, formatRupiah } from '@/lib/format'

import {
  DetailList,
  EffectiveBadge,
  HistoryItem,
  HistoryList,
  QueryContent,
  Section,
} from './detail-ui'
import {
  belowMinWageProblem,
  employeeClient,
  type EmployeeDetail,
  type EmployeeWarning,
  type MinWageCheck,
} from './employee-api'
import { parseRupiahInput } from './employee-labels'
import { invalidateEmployee, salaryQuery } from './employee-queries'
import { FormPanel } from './form-panel'

/**
 * Tab Gaji (hanya Super Admin dan Payroll Admin; `access.view_salary`). Gaji effective-dated:
 * gaji baru ditambah dengan tanggal berlaku, baris lama tidak diubah. Gaji di bawah upah minimum
 * cabang tetap bisa disimpan dengan alasan (422 `below_min_wage` tanpa alasan).
 */
export function SalaryTab({ employee }: { readonly employee: EmployeeDetail }) {
  const salary = useQuery(salaryQuery(employee.id))
  const [adding, setAdding] = useState(false)
  const [notices, setNotices] = useState<readonly EmployeeWarning[]>([])
  const canManage = employee.access.manage_salary

  const addButton = canManage ? (
    <Button
      onClick={() => {
        setAdding(true)
      }}
    >
      <Plus aria-hidden="true" />
      Tambah gaji
    </Button>
  ) : null

  return (
    <>
      <Section
        title="Gaji"
        description="Gaji pokok bulanan menurut tanggal berlaku. Tunjangan tetap diatur bersama komponen gaji."
        actions={addButton}
      >
        {notices.map((notice) => (
          <Banner
            key={notice.code}
            tone={notice.code === 'below_min_wage' ? 'warning' : 'info'}
            onDismiss={() => {
              setNotices((current) => current.filter((item) => item !== notice))
            }}
          >
            {notice.message}
          </Banner>
        ))}
        <QueryContent query={salary} label="Memuat gaji">
          {(data) => (
            <>
              <MinWageNote check={data.min_wage} />
              {data.current ? (
                <DetailList
                  items={[
                    {
                      label: 'Gaji pokok',
                      value: (
                        <span className="text-title-2 tabular-nums">
                          {formatRupiah(data.current.base_salary)}
                        </span>
                      ),
                    },
                    { label: 'Berlaku sejak', value: formatDate(data.current.effective_from) },
                  ]}
                />
              ) : (
                <p className="text-body text-ink-muted">
                  Belum ada gaji yang berlaku hari ini.
                  {canManage ? ' Tambah gaji agar karyawan ikut dihitung di payroll.' : ''}
                </p>
              )}
              {data.history.length > 0 ? (
                <div className="flex flex-col gap-2">
                  <h3 className="text-label text-ink">Riwayat gaji</h3>
                  <HistoryList label="Riwayat gaji">
                    {data.history.map((row) => (
                      <HistoryItem
                        key={row.id}
                        title={
                          <span className="tabular-nums">
                            {formatRupiah(row.base_salary)} · berlaku{' '}
                            {formatDate(row.effective_from)}
                          </span>
                        }
                        badge={
                          <EffectiveBadge
                            isCurrent={row.is_current}
                            effectiveFrom={row.effective_from}
                          />
                        }
                      >
                        {row.below_min_wage_reason ? (
                          <p className="text-table text-ink-muted">
                            Alasan di bawah upah minimum: {row.below_min_wage_reason}
                          </p>
                        ) : null}
                      </HistoryItem>
                    ))}
                  </HistoryList>
                </div>
              ) : null}
            </>
          )}
        </QueryContent>
      </Section>
      {canManage ? (
        <AddSalaryPanel
          employee={employee}
          minWage={salary.data?.min_wage ?? null}
          open={adding}
          onClose={() => {
            setAdding(false)
          }}
          onSaved={setNotices}
        />
      ) : null}
    </>
  )
}

/** Keterangan upah minimum cabang: kuning bila gaji di bawahnya, info bila nominal belum ada. */
function MinWageNote({ check }: { readonly check: MinWageCheck }) {
  if (check.status === 'below') {
    return (
      <Banner tone="warning" title="Gaji pokok di bawah upah minimum">
        {check.detail}
      </Banner>
    )
  }
  if (check.status === 'unavailable' || check.status === 'no_region') {
    return (
      <Banner tone="info" title="Upah minimum belum dapat diperiksa">
        {check.detail}
      </Banner>
    )
  }
  if (check.amount === null) return null
  return (
    <p className="text-table text-ink-muted">
      Upah minimum {check.region_name ?? 'cabang'}:{' '}
      <span className="font-semibold text-ink tabular-nums">{formatRupiah(check.amount)}</span>
    </p>
  )
}

const MAX_SALARY = BigInt(Number.MAX_SAFE_INTEGER)

const salarySchema = z.object({
  effective_from: z.string().min(1, 'Isi tanggal berlaku.'),
  base_salary: z
    .string()
    .trim()
    .min(1, 'Isi gaji pokok.')
    .refine((value) => parseRupiahInput(value) !== null, {
      error: 'Isi gaji pokok dalam rupiah penuh, contoh: 12.500.000.',
    })
    .refine(
      (value) => {
        const amount = parseRupiahInput(value)
        return amount === null || (amount > 0n && amount <= MAX_SALARY)
      },
      { error: 'Gaji pokok harus lebih dari Rp0.' },
    )
    // Aman: nilai sudah dibatasi `Number.MAX_SAFE_INTEGER`, jadi tetap bilangan bulat tepat.
    .transform((value) => Number(parseRupiahInput(value) ?? 0n)),
  below_min_wage_reason: z.string().trim().max(500),
})

function AddSalaryPanel({
  employee,
  minWage,
  open,
  onClose,
  onSaved,
}: {
  readonly employee: EmployeeDetail
  readonly minWage: MinWageCheck | null
  readonly open: boolean
  readonly onClose: () => void
  readonly onSaved: (warnings: readonly EmployeeWarning[]) => void
}) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const form = useAppForm(salarySchema, {
    effective_from: '',
    base_salary: '',
    below_min_wage_reason: '',
  })
  // Upah minimum dari 422 `below_min_wage` (cabang jabatan pada tanggal berlaku), lebih tepat
  // daripada upah minimum hari ini dari `GET /salary`.
  const [rejectedBy, setRejectedBy] = useState<MinWageCheck | null>(null)
  const typed = parseRupiahInput(useWatch({ control: form.control, name: 'base_salary' }))

  const known = rejectedBy ?? minWage
  const knownAmount = known?.amount ?? null
  const belowKnown = typed !== null && knownAmount !== null && typed < BigInt(knownAmount)
  const needsReason = belowKnown || rejectedBy !== null
  const region = known?.region_name ?? 'cabang'

  const close = () => {
    form.reset()
    setRejectedBy(null)
    onClose()
  }

  return (
    <FormPanel
      open={open}
      onClose={close}
      title="Tambah gaji"
      description={`Gaji baru untuk ${employee.full_name}. Gaji lama tetap tersimpan sebagai riwayat.`}
      submitLabel="Simpan gaji"
      form={form}
      onSave={async (values) => {
        try {
          const reason = values.below_min_wage_reason
          const result = await employeeClient.createSalary(employee.id, {
            effective_from: values.effective_from,
            base_salary: values.base_salary,
            ...(needsReason && reason !== '' ? { below_min_wage_reason: reason } : {}),
          })
          await invalidateEmployee(queryClient, employee.id)
          onSaved(result.warnings)
          toast.show({
            message: `Gaji baru disimpan, berlaku mulai ${formatDate(values.effective_from)}`,
            tone: 'success',
          })
          close()
        } catch (error) {
          const check = belowMinWageProblem(error)
          if (check) setRejectedBy(check)
          throw error
        }
      }}
    >
      <TextField
        name="effective_from"
        label="Berlaku mulai"
        type="date"
        required
        hint="Biasanya tanggal 1 bulan payroll pertama dengan gaji ini."
      />
      <TextField
        name="base_salary"
        label="Gaji pokok"
        inputMode="numeric"
        autoComplete="off"
        required
        hint="Rupiah penuh per bulan, contoh: 12.500.000"
        warning={
          needsReason
            ? `Di bawah upah minimum ${region}${
                knownAmount === null ? '' : ` ${formatRupiah(knownAmount)}`
              }. Gaji tetap bisa disimpan dengan alasan.`
            : undefined
        }
      />
      {needsReason ? (
        <TextareaField
          name="below_min_wage_reason"
          label="Alasan di bawah upah minimum"
          required
          hint="Contoh: Pekerja paruh waktu sesuai perjanjian kerja. Alasan tercatat di riwayat gaji."
        />
      ) : null}
    </FormPanel>
  )
}
