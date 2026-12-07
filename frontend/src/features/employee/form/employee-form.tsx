/**
 * Form bertahap K03 (`docs/09-ui-spec.md#k03-tambah--ubah-karyawan`). Satu React Hook Form untuk
 * semua langkah; resolver hanya melaporkan error langkah aktif saat "Lanjut" dan semua langkah
 * saat menyimpan. Error simpan (validasi atau 422 server) di langkah lain memindahkan form ke
 * langkah itu, dan ringkasan error di atas form menunjuk field-nya.
 */
import { zodResolver } from '@hookform/resolvers/zod'
import { useQueryClient } from '@tanstack/react-query'
import { useBlocker, useNavigate } from '@tanstack/react-router'
import { ArrowLeft, ArrowRight, Save } from 'lucide-react'
import {
  type ReactNode,
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from 'react'
import {
  type FieldErrors,
  type Resolver,
  type ResolverResult,
  useForm,
  useWatch,
} from 'react-hook-form'

import { ApiError } from '@/api/client'
import { Banner } from '@/components/banner'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { Form, FormSubmit } from '@/components/form/form'
import { applyServerErrors, collectErrors } from '@/components/form/form-utils'
import { Stepper } from '@/components/stepper'
import { useToast } from '@/components/toast-context'
import { Button } from '@/components/ui/button'
import type { MinWageRegion } from '@/features/org/org-api'
import { configureZodIndonesian } from '@/lib/zod-id'

import {
  belowMinWageProblem,
  type EmployeeBankAccount,
  type EmployeeContract,
  type EmployeeTaxProfile,
  type MinWageCheck,
  type SalaryAssignment,
} from '../detail/employee-api'
import { joinIndonesian } from '../detail/employee-labels'
import { invalidateEmployee } from '../detail/employee-queries'
import { draftClient, draftKeys } from './draft-api'
import {
  afterPartialSave,
  changedSections,
  createEmployee,
  SECTION_LABELS,
  type SaveOutcome,
  updateEmployee,
} from './employee-form-save'
import {
  buildEmployeeFormSchema,
  type MinWageInfo,
  minWageInfo,
  type SchemaContext,
} from './employee-form-schema'
import {
  JobStep,
  type OrgLists,
  PersonalStep,
  SalaryStep,
  TaxBankStep,
} from './employee-form-steps'
import {
  ALL_STEPS,
  type EmployeeFormValues,
  type StepId,
  stepOfField,
  stepsFor,
} from './employee-form-values'
import { setFollowUp } from './follow-up-store'

export interface EmployeeFormProps {
  readonly mode: 'create' | 'edit'
  readonly includeSalary: boolean
  readonly initialValues: EmployeeFormValues
  /** Nilai pembanding mode ubah (data dari API); bawaan `initialValues`. */
  readonly baseline?: EmployeeFormValues
  readonly initialStep?: StepId | undefined
  readonly org: OrgLists
  readonly minWageRegions: readonly MinWageRegion[]
  /** Mode tambah: draf yang sedang dilanjutkan. */
  readonly draftId?: string | undefined
  readonly onDraftSaved?: (id: string) => void
  /** Mode ubah. */
  readonly employee?: EditTarget | undefined
}

export interface EditTarget {
  readonly id: string
  readonly fullName: string
  readonly nikMasked: string
  readonly currentContract: EmployeeContract | null
  readonly currentTax: EmployeeTaxProfile | null
  readonly bankAccounts: readonly EmployeeBankAccount[]
  readonly currentSalary: SalaryAssignment | null
}

type Intent = 'next' | 'save'

interface ResolverContext {
  readonly schema: SchemaContext
  readonly stepId: StepId
}

export function EmployeeForm({
  mode,
  includeSalary,
  initialValues,
  baseline,
  initialStep,
  org,
  minWageRegions,
  draftId: initialDraftId,
  onDraftSaved,
  employee,
}: EmployeeFormProps) {
  configureZodIndonesian()
  const create = mode === 'create'
  const steps = stepsFor(includeSalary)
  const queryClient = useQueryClient()
  const toast = useToast()
  const navigate = useNavigate()

  const [stepIndex, setStepIndex] = useState(() =>
    Math.max(
      0,
      steps.findIndex((step) => step.id === initialStep),
    ),
  )
  const step = steps[stepIndex] ?? ALL_STEPS[0]
  const isLast = stepIndex === steps.length - 1
  const [initial, setInitial] = useState(() => baseline ?? initialValues)
  const [rejectedBy, setRejectedBy] = useState<MinWageCheck | null>(null)
  const [partial, setPartial] = useState<SaveOutcome | null>(null)
  const draftIdRef = useRef<string | null>(initialDraftId ?? null)
  const allowLeave = useRef(false)
  const intent = useRef<Intent>('next')
  const scope = useRef<'step' | 'all'>('step')

  const resolver = useMemo<Resolver<EmployeeFormValues, ResolverContext>>(
    () => async (values, context, options) => {
      if (!context) return { values, errors: {} }
      const schema = buildEmployeeFormSchema(context.schema)
      const result = (await zodResolver(schema)(
        values,
        context,
        options as never,
      )) as unknown as ResolverResult<EmployeeFormValues>
      if (scope.current === 'all') {
        return Object.keys(result.errors).length === 0 ? { values, errors: {} } : result
      }
      const errors = Object.fromEntries(
        Object.entries(result.errors).filter(([key]) => stepOfField(key) === context.stepId),
      ) as FieldErrors<EmployeeFormValues>
      return Object.keys(errors).length === 0 ? { values, errors: {} } : { values: {}, errors }
    },
    [],
  )

  // Upah minimum cabang (dari wilayahnya, atau dari 422 `below_min_wage` yang memakai cabang
  // pada tanggal berlaku gaji, jadi lebih tepat).
  const minWageOf = useCallback(
    (branchId: string) => minWageInfo(branchId, org.branches, minWageRegions, rejectedBy),
    [org.branches, minWageRegions, rejectedBy],
  )
  const hasNpwp = Boolean(employee?.currentTax?.npwp_masked)
  const resolverContext = useMemo<ResolverContext>(
    () => ({
      schema: { mode, includeSalary, initial, hasNpwp, minWageOf },
      stepId: step.id,
    }),
    [mode, includeSalary, initial, hasNpwp, minWageOf, step.id],
  )

  const form = useForm<EmployeeFormValues, ResolverContext>({
    resolver,
    context: resolverContext,
    defaultValues: baseline ?? initialValues,
    mode: 'onTouched',
    shouldFocusError: false,
  })
  // Isian yang belum tersimpan (mis. "Lengkapi data" setelah simpan sebagian) dimuat di atas nilai
  // dari API, jadi langsung dihitung sebagai perubahan.
  const unsavedApplied = useRef(false)
  useEffect(() => {
    if (unsavedApplied.current) return
    unsavedApplied.current = true
    if (baseline && baseline !== initialValues) {
      form.reset(initialValues, { keepDefaultValues: true })
    }
  }, [baseline, form, initialValues])
  const isDirty = form.formState.isDirty
  const branchId = useWatch({ control: form.control, name: 'job.branch_id' })
  const minWage = minWageOf(branchId)

  useJoinDateDefaults(form, create)

  // Pindah langkah: fokus ke judul langkah (browser ikut menggulir ke sana) agar pembaca layar
  // dan keyboard mulai dari atas langkah.
  const headingRef = useRef<HTMLHeadingElement>(null)
  const [focusRequest, setFocusRequest] = useState(0)
  useLayoutEffect(() => {
    if (focusRequest > 0) headingRef.current?.focus()
  }, [focusRequest])
  const goTo = (index: number) => {
    setStepIndex(index)
    setFocusRequest((count) => count + 1)
  }

  // Simpan gagal karena error di langkah lain (validasi atau 422 server): pindah ke langkah
  // pertama yang punya error. Diperbarui saat render (bukan efek) begitu jumlah submit berubah.
  const submitCount = form.formState.submitCount
  const errors = form.formState.errors
  const [handledSubmit, setHandledSubmit] = useState(submitCount)
  if (submitCount !== handledSubmit) {
    setHandledSubmit(submitCount)
    const names = collectErrors(errors).map((item) => item.name)
    if (names.length > 0 && !names.some((name) => stepOfField(name) === step.id)) {
      const target = steps.findIndex((item) => names.some((name) => stepOfField(name) === item.id))
      if (target >= 0) setStepIndex(target)
    }
  }

  const leave = (to: () => Promise<void>) => {
    allowLeave.current = true
    return to()
  }

  const saveDraft = async (): Promise<void> => {
    const values = form.getValues()
    const summary = await draftClient.save(draftIdRef.current, {
      step: step.id,
      values,
      includeSalary,
    })
    draftIdRef.current = summary.id
    form.reset(values, { keepErrors: true, keepTouched: true, keepSubmitCount: true })
    await queryClient.invalidateQueries({ queryKey: draftKeys.list })
    onDraftSaved?.(summary.id)
  }

  const saveCreate = async (values: EmployeeFormValues) => {
    const check = minWageOf(values.job.branch_id)
    const outcome = await createEmployee(values, {
      includeSalary,
      minWage: check.amount,
      belowMinWageRejected: check.rejected,
    })
    const id = outcome.employeeId
    if (draftIdRef.current) {
      const draft = draftIdRef.current
      // Draf tidak diperlukan lagi; gagal hapus tidak membatalkan karyawan yang sudah tersimpan.
      await draftClient.remove(draft).catch(() => undefined)
      queryClient.removeQueries({ queryKey: draftKeys.detail(draft) })
      await queryClient.invalidateQueries({ queryKey: draftKeys.list })
    }
    await queryClient.invalidateQueries({ queryKey: ['employees'] })
    setFollowUp(id, {
      failures: outcome.failures.map(({ section, message }) => ({ section, message })),
      salaryByPayroll: !includeSalary,
      salaryWarnings: outcome.salaryWarnings,
      values: outcome.failures.length > 0 ? values : null,
    })
    const name = values.full_name.trim()
    toast.show({
      tone: outcome.failures.length > 0 ? 'info' : 'success',
      message:
        outcome.failures.length > 0
          ? `${name} disimpan; ${joinIndonesian(
              outcome.failures.map((failure) => SECTION_LABELS[failure.section]),
            )} belum tersimpan`
          : includeSalary
            ? `${name} disimpan`
            : `${name} disimpan dengan status Gaji belum diatur. Gaji diisi oleh Payroll Admin`,
    })
    await leave(() => navigate({ to: '/karyawan/$employeeId', params: { employeeId: id } }))
  }

  const saveEdit = async (values: EmployeeFormValues) => {
    if (!employee) return
    const check = minWageOf(values.job.branch_id)
    const context = {
      includeSalary,
      minWage: check.amount,
      belowMinWageRejected: check.rejected,
      initial,
    }
    if (changedSections(values, context).length === 0) {
      toast.show({ tone: 'info', message: 'Belum ada perubahan untuk disimpan' })
      return
    }
    const outcome = await updateEmployee(employee.id, values, context)
    await invalidateEmployee(queryClient, employee.id)
    if (outcome.failures.length === 0) {
      setFollowUp(employee.id, {
        failures: [],
        salaryByPayroll: false,
        salaryWarnings: outcome.salaryWarnings,
        values: null,
      })
      toast.show({ tone: 'success', message: `Perubahan ${values.full_name.trim()} disimpan` })
      await leave(() =>
        navigate({ to: '/karyawan/$employeeId', params: { employeeId: employee.id } }),
      )
      return
    }
    // Sebagian tersimpan: bagian yang berhasil menjadi nilai awal baru, bagian yang gagal tetap
    // terisi dengan error di field-nya.
    const { nextInitial, nextValues } = afterPartialSave(values, initial, outcome.saved)
    setInitial(nextInitial)
    for (const key of Object.keys(nextValues) as (keyof EmployeeFormValues)[]) {
      if (nextValues[key] !== values[key]) form.setValue(key, nextValues[key])
    }
    // Nilai awal baru untuk penanda "ada perubahan"; isian dan hitungan simpan tetap.
    form.reset(nextInitial, { keepValues: true, keepSubmitCount: true, keepIsSubmitted: true })
    setPartial(outcome)
    for (const failure of outcome.failures) {
      const check = belowMinWageProblem(failure.error)
      if (check) setRejectedBy(check)
    }
    const [first, ...rest] = outcome.failures
    for (const failure of rest) applyServerErrors(form, failure.error)
    if (first) throw first.error
  }

  const onSubmit = async (values: EmployeeFormValues) => {
    if (intent.current === 'next') {
      goTo(Math.min(stepIndex + 1, steps.length - 1))
      return
    }
    setPartial(null)
    if (create) await saveCreate(values)
    else await saveEdit(values)
  }

  const blocker = useBlocker({
    shouldBlockFn: ({ current, next }) =>
      !allowLeave.current && isDirty && current.pathname !== next.pathname,
    enableBeforeUnload: () => !allowLeave.current && isDirty,
    withResolver: true,
  })
  const decided = useRef(false)

  return (
    <div className="flex min-w-0 flex-col gap-5">
      <Stepper
        steps={steps}
        current={stepIndex}
        description={step.description}
        label="Langkah form karyawan"
      />
      {partial ? <PartialSaveBanner outcome={partial} /> : null}
      <Form
        form={form}
        onSubmit={onSubmit}
        aria-label={create ? 'Tambah karyawan' : `Ubah ${employee?.fullName ?? 'karyawan'}`}
        className="gap-6 rounded-lg border border-line bg-surface p-4 shadow-card sm:p-6"
      >
        <h2 ref={headingRef} tabIndex={-1} className="text-title-2 text-ink outline-none">
          <span className="sr-only">
            Langkah {stepIndex + 1} dari {steps.length}:{' '}
          </span>
          {step.label}
        </h2>
        <StepBody id={step.id} mode={mode} org={org} minWage={minWage} employee={employee} />
        <div className="flex flex-col-reverse gap-2 border-t border-line pt-4 sm:flex-row sm:flex-wrap sm:items-center">
          {stepIndex > 0 ? (
            <Button
              type="button"
              variant="outline"
              onClick={() => {
                goTo(stepIndex - 1)
              }}
            >
              <ArrowLeft aria-hidden="true" />
              Kembali
            </Button>
          ) : null}
          <div className="flex flex-col-reverse gap-2 sm:ml-auto sm:flex-row sm:flex-wrap">
            {create ? <SaveDraftButton onSave={saveDraft} /> : null}
            {!isLast ? (
              <FormSubmit
                variant={create ? 'default' : 'outline'}
                onClick={() => {
                  intent.current = 'next'
                  scope.current = 'step'
                }}
              >
                Lanjut
                <ArrowRight aria-hidden="true" />
              </FormSubmit>
            ) : null}
            {isLast || !create ? (
              <FormSubmit
                onClick={() => {
                  intent.current = 'save'
                  scope.current = 'all'
                }}
                pendingLabel="Menyimpan"
              >
                {create ? 'Simpan karyawan' : 'Simpan perubahan'}
              </FormSubmit>
            ) : null}
          </div>
        </div>
      </Form>
      <ConfirmDialog
        open={blocker.status === 'blocked'}
        onOpenChange={(open) => {
          if (open) return
          // Tombol "Buang"/"Simpan" memutuskan sendiri; tutup tanpa keputusan = tetap di sini.
          queueMicrotask(() => {
            if (!decided.current) blocker.reset?.()
            decided.current = false
          })
        }}
        tone="primary"
        title={create ? 'Simpan draf sebelum keluar?' : 'Buang perubahan?'}
        description={
          create
            ? 'Isian karyawan baru belum disimpan. Simpan sebagai draf untuk dilanjutkan nanti dari Draf tersimpan.'
            : 'Perubahan data karyawan ini belum disimpan dan akan hilang bila Anda keluar.'
        }
        cancelLabel="Lanjut mengisi"
        confirmLabel={create ? 'Simpan draf' : 'Buang perubahan'}
        {...(create
          ? {
              secondaryAction: {
                label: 'Buang isian',
                onAction: () => {
                  decided.current = true
                  allowLeave.current = true
                  blocker.proceed?.()
                },
              },
            }
          : {})}
        onConfirm={async () => {
          if (create) await saveDraft()
          decided.current = true
          allowLeave.current = true
          blocker.proceed?.()
        }}
      />
    </div>
  )
}

function StepBody({
  id,
  mode,
  org,
  minWage,
  employee,
}: {
  readonly id: StepId
  readonly mode: 'create' | 'edit'
  readonly org: OrgLists
  readonly minWage: MinWageInfo
  readonly employee: EditTarget | undefined
}): ReactNode {
  switch (id) {
    case 'pribadi':
      return <PersonalStep mode={mode} nikMasked={employee?.nikMasked} />
    case 'pekerjaan':
      return (
        <JobStep
          mode={mode}
          org={org}
          currentContract={employee?.currentContract}
          employeeId={employee?.id}
        />
      )
    case 'pajak':
      return (
        <TaxBankStep
          mode={mode}
          currentTax={employee?.currentTax}
          bankAccounts={employee?.bankAccounts}
        />
      )
    case 'gaji':
      return <SalaryStep mode={mode} minWage={minWage} currentSalary={employee?.currentSalary} />
  }
}

/** 409 (batas draf) dan 422 (draf terlalu besar) membawa alasan dari server; selain itu coba lagi. */
function draftSaveError(error: unknown): string {
  if (error instanceof ApiError && (error.status === 409 || error.status === 422)) {
    const reason = error.fieldErrors[0]?.message ?? error.problem?.detail
    if (reason) return `Draf belum tersimpan. ${reason}`
  }
  return 'Draf belum tersimpan. Coba lagi.'
}

/** "Simpan draf": tidak memvalidasi (draf boleh setengah jadi), hasilnya diumumkan di tombol. */
function SaveDraftButton({ onSave }: { readonly onSave: () => Promise<void> }) {
  const toast = useToast()
  const [pending, setPending] = useState(false)
  return (
    <Button
      type="button"
      variant="outline"
      aria-busy={pending || undefined}
      onClick={() => {
        if (pending) return
        setPending(true)
        onSave()
          .then(() => {
            toast.show({ tone: 'success', message: 'Draf disimpan' })
          })
          .catch((error: unknown) => {
            toast.show({ tone: 'error', message: draftSaveError(error) })
          })
          .finally(() => {
            setPending(false)
          })
      }}
    >
      <Save aria-hidden="true" />
      Simpan draf
    </Button>
  )
}

function PartialSaveBanner({ outcome }: { readonly outcome: SaveOutcome }) {
  const saved = outcome.saved.map((section) => SECTION_LABELS[section])
  const failed = outcome.failures.map((failure) => SECTION_LABELS[failure.section])
  return (
    <Banner tone="warning" title={`Sebagian perubahan belum tersimpan: ${joinIndonesian(failed)}`}>
      {saved.length > 0 ? `${capitalize(joinIndonesian(saved))} sudah tersimpan. ` : ''}
      Perbaiki isian yang ditandai, lalu simpan lagi; bagian yang sudah tersimpan tidak dikirim
      ulang.
    </Banner>
  )
}

function capitalize(text: string): string {
  return text.charAt(0).toUpperCase() + text.slice(1)
}

/**
 * Mode tambah: tanggal masuk mengisi tanggal mulai kontrak dan tanggal berlaku gaji yang masih
 * kosong atau masih sama dengan tanggal masuk sebelumnya.
 */
function useJoinDateDefaults(
  form: ReturnType<typeof useForm<EmployeeFormValues>>,
  enabled: boolean,
) {
  const joinDate = useWatch({ control: form.control, name: 'join_date' })
  const previous = useRef(joinDate)
  useEffect(() => {
    const before = previous.current
    previous.current = joinDate
    if (!enabled || joinDate === before) return
    for (const name of ['contract.start_date', 'salary.effective_from'] as const) {
      const current = form.getValues(name)
      if (current === '' || current === before) {
        form.setValue(name, joinDate, { shouldDirty: true })
      }
    }
  }, [enabled, form, joinDate])
}
