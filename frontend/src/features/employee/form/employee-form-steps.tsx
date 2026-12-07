/**
 * Isi tiap langkah K03. Langkah hanya merender field; validasi, simpan, dan navigasi langkah ada
 * di `employee-form.tsx`.
 */
import { useMemo } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'

import { Banner } from '@/components/banner'
import { SelectField, type SelectOption, TextareaField, TextField } from '@/components/form/form'
import type { Branch, Department, Entity, Grade, Position } from '@/features/org/org-api'
import { formatDate, formatRupiah } from '@/lib/format'

import type {
  EmployeeBankAccount,
  EmployeeContract,
  EmployeeTaxProfile,
  SalaryAssignment,
} from '../detail/employee-api'
import {
  bankName,
  CONTRACT_TYPE_LABELS,
  GENDER_LABELS,
  MARITAL_LABELS,
  RELIGION_LABELS,
  WORK_PATTERN_LABELS,
} from '../detail/employee-labels'
import { type MinWageInfo, needsMinWageReason } from './employee-form-schema'
import { type EmployeeFormValues, OTHER_BANK, type PtkpStatus } from './employee-form-values'
import { CheckboxField, FieldGroup, ManagerField, RupiahField } from './form-fields'

type Values = EmployeeFormValues

function options<T extends string>(labels: Readonly<Record<T, string>>): SelectOption[] {
  return (Object.entries(labels) as [T, string][]).map(([value, label]) => ({ value, label }))
}

const FULL_WIDTH = 'sm:col-span-2'

export function PersonalStep({
  mode,
  nikMasked,
}: {
  readonly mode: 'create' | 'edit'
  readonly nikMasked?: string | undefined
}) {
  const create = mode === 'create'
  return (
    <FieldGroup title="Identitas dan kontak">
      <TextField<Values>
        name="full_name"
        label="Nama lengkap"
        required
        autoComplete="off"
        hint="Sesuai KTP, contoh: Rizky Pratama"
      />
      <TextField<Values>
        name="employee_number"
        label="No. karyawan"
        autoComplete="off"
        hint={
          create
            ? 'Kosongkan untuk nomor otomatis berikutnya, contoh: 00042'
            : 'Huruf, angka, titik, garis miring, tanda hubung, atau garis bawah'
        }
      />
      <TextField<Values>
        name="nik"
        label={create ? 'NIK' : 'NIK baru'}
        required={create}
        inputMode="numeric"
        autoComplete="off"
        maxLength={16}
        hint={
          create
            ? '16 digit sesuai KTP, contoh: 3174010101900012'
            : `NIK tersimpan ${nikMasked ?? ''} tidak ditampilkan. Isi 16 digit hanya bila NIK berubah.`
        }
      />
      <TextField<Values>
        name="email"
        label="Email kerja"
        type="email"
        required
        autoComplete="off"
        hint="Unik per perusahaan, contoh: rizky.pratama@nusantara.co.id"
      />
      <TextField<Values>
        name="phone"
        label="No. HP"
        type="tel"
        autoComplete="off"
        hint="Contoh: 0812-3456-7890"
      />
      <TextField<Values> name="birth_place" label="Tempat lahir" hint="Contoh: Bandung" />
      <TextField<Values> name="birth_date" label="Tanggal lahir" type="date" />
      <SelectField<Values>
        name="gender"
        label="Jenis kelamin"
        placeholder="Pilih jenis kelamin"
        options={options(GENDER_LABELS)}
      />
      <SelectField<Values>
        name="religion"
        label="Agama"
        placeholder="Pilih agama"
        options={options(RELIGION_LABELS)}
      />
      <SelectField<Values>
        name="marital_status"
        label="Status pernikahan"
        placeholder="Pilih status pernikahan"
        options={options(MARITAL_LABELS)}
      />
      <TextareaField<Values>
        name="address"
        label="Alamat"
        className={FULL_WIDTH}
        hint="Alamat tinggal saat ini, contoh: Jl. Merdeka No. 10, Bandung"
      />
    </FieldGroup>
  )
}

export interface OrgLists {
  readonly entities: readonly Entity[]
  readonly branches: readonly Branch[]
  readonly departments: readonly Department[]
  readonly positions: readonly Position[]
  readonly grades: readonly Grade[]
}

const byName = <T extends { readonly name: string }>(a: T, b: T) => a.name.localeCompare(b.name)

export function JobStep({
  mode,
  org,
  currentContract,
  employeeId,
}: {
  readonly mode: 'create' | 'edit'
  readonly org: OrgLists
  readonly currentContract?: EmployeeContract | null | undefined
  readonly employeeId?: string | undefined
}) {
  const create = mode === 'create'
  const { control } = useFormContext<Values>()
  const [entityId, departmentId, contractType, addContract] = useWatch({
    control,
    name: ['job.entity_id', 'job.department_id', 'contract.type', 'contract.add'],
  })

  const entityOptions = useMemo(
    () =>
      [...org.entities]
        .sort((a, b) => a.legal_name.localeCompare(b.legal_name))
        .map((entity) => ({ value: entity.id, label: entity.legal_name })),
    [org.entities],
  )
  const branchOptions = useMemo(
    () =>
      org.branches
        .filter((branch) => branch.entity_id === entityId)
        .sort(byName)
        .map((branch) => ({ value: branch.id, label: branch.name })),
    [org.branches, entityId],
  )
  const departmentOptions = useMemo(
    () => [...org.departments].sort(byName).map((item) => ({ value: item.id, label: item.name })),
    [org.departments],
  )
  const positionOptions = useMemo(
    () =>
      org.positions
        .filter(
          (position) =>
            departmentId === '' ||
            position.department_id === null ||
            position.department_id === departmentId,
        )
        .sort(byName)
        .map((position) => ({ value: position.id, label: position.name })),
    [org.positions, departmentId],
  )
  const gradeOptions = useMemo(
    () => [...org.grades].sort(byName).map((grade) => ({ value: grade.id, label: grade.name })),
    [org.grades],
  )
  const contractFields = create || addContract
  const needsEnd = contractType === 'pkwt' || contractType === 'probation'

  return (
    <div className="flex flex-col gap-8">
      <FieldGroup
        title="Penempatan"
        description={
          create
            ? undefined
            : 'Perubahan penempatan disimpan sebagai jabatan baru mulai tanggal berlaku; jabatan lama tetap di riwayat.'
        }
      >
        <TextField<Values>
          name="join_date"
          label="Tanggal masuk"
          type="date"
          required
          hint={create ? 'Jabatan awal berlaku sejak tanggal ini.' : undefined}
        />
        {create ? null : (
          <TextField<Values>
            name="job.effective_from"
            label="Jabatan baru berlaku mulai"
            type="date"
            hint="Wajib bila entitas, cabang, departemen, jabatan, grade, atasan, atau pola kerja diubah."
          />
        )}
        <SelectField<Values>
          name="job.entity_id"
          label="Entitas"
          required
          placeholder="Pilih entitas"
          options={entityOptions}
        />
        <SelectField<Values>
          name="job.branch_id"
          label="Cabang"
          required
          placeholder={entityId === '' ? 'Pilih entitas dulu' : 'Pilih cabang'}
          options={branchOptions}
          hint="Upah minimum dan zona waktu kehadiran mengikuti cabang."
        />
        <SelectField<Values>
          name="job.department_id"
          label="Departemen"
          placeholder="Tanpa departemen"
          options={departmentOptions}
        />
        <SelectField<Values>
          name="job.position_id"
          label="Jabatan"
          placeholder="Belum diatur"
          options={positionOptions}
          hint="Daftar mengikuti departemen terpilih, ditambah jabatan lintas departemen."
        />
        <SelectField<Values>
          name="job.grade_id"
          label="Grade"
          placeholder="Belum diatur"
          options={gradeOptions}
        />
        <SelectField<Values>
          name="job.work_pattern"
          label="Pola kerja"
          required
          options={options(WORK_PATTERN_LABELS)}
          hint="Dipakai untuk hitungan lembur."
        />
        <div className={FULL_WIDTH}>
          <ManagerField excludeId={employeeId} />
        </div>
      </FieldGroup>
      <FieldGroup
        title={create ? 'Kontrak awal' : 'Kontrak'}
        description={create ? undefined : <ContractSummary contract={currentContract ?? null} />}
      >
        {create ? null : (
          <CheckboxField
            name="contract.add"
            label="Tambah kontrak baru"
            hint="Untuk perpanjangan atau perubahan status kerja. Kontrak lama tetap tersimpan."
            className={FULL_WIDTH}
          />
        )}
        {contractFields ? (
          <>
            <SelectField<Values>
              name="contract.type"
              label="Status kerja"
              required
              placeholder="Pilih status kerja"
              options={options(CONTRACT_TYPE_LABELS)}
            />
            <TextField<Values>
              name="contract.start_date"
              label="Mulai kontrak"
              type="date"
              required
              hint={create ? 'Biasanya sama dengan tanggal masuk.' : undefined}
            />
            {needsEnd ? (
              <TextField<Values>
                name="contract.end_date"
                label="Kontrak berakhir"
                type="date"
                required
                hint="Total PKWT termasuk perpanjangan paling lama 5 tahun."
              />
            ) : null}
          </>
        ) : null}
      </FieldGroup>
    </div>
  )
}

function ContractSummary({ contract }: { readonly contract: EmployeeContract | null }) {
  if (!contract) return <>Belum ada kontrak yang berlaku.</>
  const period = contract.end_date
    ? `${formatDate(contract.start_date)} – ${formatDate(contract.end_date)}`
    : `sejak ${formatDate(contract.start_date)}`
  return (
    <>
      Kontrak berlaku: {CONTRACT_TYPE_LABELS[contract.type]}, {period}.
    </>
  )
}

const PTKP_LABELS: Readonly<Record<PtkpStatus, string>> = {
  'TK/0': 'TK/0 · tidak kawin, tanpa tanggungan',
  'TK/1': 'TK/1 · tidak kawin, 1 tanggungan',
  'TK/2': 'TK/2 · tidak kawin, 2 tanggungan',
  'TK/3': 'TK/3 · tidak kawin, 3 tanggungan',
  'K/0': 'K/0 · kawin, tanpa tanggungan',
  'K/1': 'K/1 · kawin, 1 tanggungan',
  'K/2': 'K/2 · kawin, 2 tanggungan',
  'K/3': 'K/3 · kawin, 3 tanggungan',
}

/** Kode bank kliring yang umum; bank lain diisi kodenya. */
const BANK_CODES = ['002', '008', '009', '011', '013', '014', '016', '022', '028', '200', '451']

const BANK_OPTIONS: SelectOption[] = [
  ...BANK_CODES.map((code) => ({ value: code, label: `${bankName(code)} (${code})` })).sort(
    (a, b) => a.label.localeCompare(b.label),
  ),
  { value: OTHER_BANK, label: 'Bank lain (isi kode)' },
]

export function TaxBankStep({
  mode,
  currentTax,
  bankAccounts,
}: {
  readonly mode: 'create' | 'edit'
  readonly currentTax?: EmployeeTaxProfile | null | undefined
  readonly bankAccounts?: readonly EmployeeBankAccount[] | undefined
}) {
  const create = mode === 'create'
  const { control } = useFormContext<Values>()
  const [bankCodeValue, removeNpwp] = useWatch({
    control,
    name: ['bank_account.bank_code', 'tax_profile.remove_npwp'],
  })
  const hasNpwp = Boolean(currentTax?.npwp_masked)

  return (
    <div className="flex flex-col gap-8">
      <FieldGroup
        title="Pajak"
        description={
          create
            ? 'Profil pajak berlaku sejak tanggal masuk. Kosongkan status PTKP untuk mengisinya nanti.'
            : currentTax
              ? `Profil pajak berlaku: ${currentTax.ptkp_status}, NPWP ${currentTax.npwp_masked ?? 'belum ada'} (sejak ${formatDate(currentTax.effective_from)}). Perubahan disimpan sebagai profil baru mulai tanggal berlaku.`
              : 'Belum ada profil pajak.'
        }
      >
        {removeNpwp ? null : (
          <TextField<Values>
            name="tax_profile.npwp"
            label={create ? 'NPWP' : 'NPWP baru'}
            inputMode="numeric"
            autoComplete="off"
            maxLength={16}
            hint={
              create
                ? '16 digit (NIK boleh dipakai sebagai NPWP). Kosongkan bila belum punya NPWP.'
                : hasNpwp
                  ? 'NPWP tersimpan tidak ditampilkan. Ketik 16 digit bila NPWP berubah atau profil pajak diubah.'
                  : '16 digit. Kosongkan bila belum punya NPWP.'
            }
          />
        )}
        <SelectField<Values>
          name="tax_profile.ptkp_status"
          label="Status PTKP"
          placeholder={create ? 'Isi nanti' : 'Pilih status PTKP'}
          options={options(PTKP_LABELS)}
          hint="Menentukan kategori TER PPh 21."
        />
        {create ? null : (
          <TextField<Values>
            name="tax_profile.effective_from"
            label="Profil pajak baru berlaku mulai"
            type="date"
            hint="Wajib bila NPWP atau status PTKP diubah."
          />
        )}
        {!create && hasNpwp ? (
          <CheckboxField
            name="tax_profile.remove_npwp"
            label="Karyawan tidak lagi memakai NPWP"
            className={FULL_WIDTH}
          />
        ) : null}
      </FieldGroup>

      <FieldGroup title="BPJS">
        <TextField<Values>
          name="bpjs.bpjs_tk_number"
          label="No. KPJ BPJS Ketenagakerjaan"
          inputMode="numeric"
          autoComplete="off"
          hint="8–20 digit"
        />
        <TextField<Values>
          name="bpjs.bpjs_kes_number"
          label="No. kartu BPJS Kesehatan"
          inputMode="numeric"
          autoComplete="off"
          hint="8–20 digit, contoh: 0001234567890"
        />
        <TextField<Values>
          name="bpjs.extra_family_count"
          label="Anggota keluarga tambahan BPJS Kesehatan"
          inputMode="numeric"
          autoComplete="off"
          hint="0–10 orang di luar tanggungan utama; iuran 1% per orang."
        />
        <CheckboxField
          name="bpjs.jp_enrolled"
          label="Ikut program Jaminan Pensiun"
          className="sm:self-center"
        />
      </FieldGroup>

      <FieldGroup
        title={create ? 'Rekening gaji' : 'Rekening gaji baru'}
        description={
          create ? (
            'Boleh dilengkapi nanti. Rekening pertama menjadi rekening utama.'
          ) : (
            <BankSummary accounts={bankAccounts ?? []} />
          )
        }
      >
        <SelectField<Values>
          name="bank_account.bank_code"
          label="Bank"
          placeholder="Pilih bank"
          options={BANK_OPTIONS}
        />
        {bankCodeValue === OTHER_BANK ? (
          <TextField<Values>
            name="bank_account.bank_code_other"
            label="Kode bank"
            inputMode="numeric"
            maxLength={3}
            autoComplete="off"
            hint="3 digit kode kliring, contoh: 014"
          />
        ) : null}
        <TextField<Values>
          name="bank_account.account_number"
          label="Nomor rekening"
          inputMode="numeric"
          autoComplete="off"
          hint="5–20 digit tanpa titik atau spasi"
        />
        <TextField<Values>
          name="bank_account.account_name"
          label="Nama pemilik rekening"
          autoComplete="off"
          hint="Sesuai buku tabungan"
        />
      </FieldGroup>
    </div>
  )
}

function BankSummary({ accounts }: { readonly accounts: readonly EmployeeBankAccount[] }) {
  if (accounts.length === 0)
    return <>Belum ada rekening. Rekening pertama menjadi rekening utama.</>
  const primary = accounts.find((account) => account.is_primary) ?? accounts[0]
  return (
    <>
      Rekening utama:{' '}
      {primary ? `${bankName(primary.bank_code)} ${primary.account_number_masked}` : '—'}. Isi di
      bawah hanya untuk menambah rekening baru; rekening baru menjadi rekening utama dan rekening
      lama tetap tersimpan.
    </>
  )
}

export function SalaryStep({
  mode,
  minWage,
  currentSalary,
}: {
  readonly mode: 'create' | 'edit'
  readonly minWage: MinWageInfo
  readonly currentSalary?: SalaryAssignment | null | undefined
}) {
  const create = mode === 'create'
  const { control } = useFormContext<Values>()
  const baseSalary = useWatch({ control, name: 'salary.base_salary' })
  const needsReason = needsMinWageReason(baseSalary, minWage.amount, minWage.rejected)
  const region = minWage.regionName ?? 'cabang'

  return (
    <div className="flex flex-col gap-4">
      {minWage.status === 'unavailable' || minWage.status === 'no_region' ? (
        <Banner tone="info" title="Upah minimum belum dapat diperiksa">
          {minWage.detail ??
            (minWage.status === 'no_region'
              ? 'Cabang ini belum punya wilayah upah minimum. Gaji tetap bisa disimpan; atur wilayahnya di Organisasi, tab Cabang.'
              : `Nominal upah minimum ${region} yang berlaku belum tersedia. Gaji tetap bisa disimpan tanpa pemeriksaan.`)}
        </Banner>
      ) : null}
      <FieldGroup
        title="Gaji pokok"
        description={
          create
            ? 'Tunjangan tetap diatur bersama komponen gaji.'
            : currentSalary
              ? `Gaji berlaku: ${formatRupiah(currentSalary.base_salary)} sejak ${formatDate(currentSalary.effective_from)}. Isi di bawah hanya untuk menambah gaji baru; gaji lama tetap di riwayat.`
              : 'Belum ada gaji yang berlaku.'
        }
      >
        <TextField<Values>
          name="salary.effective_from"
          label="Berlaku mulai"
          type="date"
          required={create}
          hint={create ? 'Bawaan tanggal masuk.' : 'Wajib bila menambah gaji baru.'}
        />
        <RupiahField
          name="salary.base_salary"
          label="Gaji pokok per bulan"
          required={create}
          hint={
            minWage.status === 'known' && minWage.amount !== null
              ? `Rupiah penuh, contoh: 12.500.000. Upah minimum ${region}: ${formatRupiah(minWage.amount)}.`
              : 'Rupiah penuh, contoh: 12.500.000'
          }
          warning={
            needsReason
              ? `Di bawah upah minimum ${region}${
                  minWage.amount === null ? '' : ` ${formatRupiah(minWage.amount)}`
                }. Gaji tetap bisa disimpan dengan alasan.`
              : undefined
          }
        />
        {needsReason ? (
          <TextareaField<Values>
            name="salary.below_min_wage_reason"
            label="Alasan di bawah upah minimum"
            required
            className={FULL_WIDTH}
            hint="Contoh: Pekerja paruh waktu sesuai perjanjian kerja. Alasan tercatat di riwayat gaji."
          />
        ) : null}
      </FieldGroup>
    </div>
  )
}
