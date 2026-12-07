/**
 * K04 Impor karyawan (HRIS-012), `/karyawan/impor`: unggah CSV, petakan kolom, periksa hasil
 * validasi server per baris, lalu impor baris yang valid. Isi file dan hasil validasi hanya di
 * memori tab (tidak di Web Storage); memuat ulang halaman memulai dari awal.
 */
import { getRouteApi, Link } from '@tanstack/react-router'
import { ArrowLeft } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'

import { PageHeader } from '@/components/page-header'
import { Stepper } from '@/components/stepper'
import { ScopeNotSetNotice } from '@/features/access/scope-not-set'
import { useScopeMissing } from '@/features/access/use-access'

import { createIncludesSalary } from '../form/employee-form-values'
import { autoMatch, type ColumnMapping, importFieldsFor } from './import-fields'
import { MappingStep } from './mapping-step'
import type { CsvFile } from './read-csv-file'
import { UploadStep } from './upload-step'

const route = getRouteApi('/app/karyawan/impor')

const STEPS = [
  { id: 'unggah', label: 'Unggah file' },
  { id: 'petakan', label: 'Petakan kolom' },
  { id: 'periksa', label: 'Periksa data' },
  { id: 'selesai', label: 'Selesai' },
] as const

type StepId = (typeof STEPS)[number]['id']

const DESCRIPTIONS: Record<StepId, string> = {
  unggah: 'Pilih file CSV berisi data karyawan baru, satu karyawan per baris.',
  petakan: 'Cocokkan kolom di file dengan data karyawan.',
  periksa: 'Hanya baris valid yang diimpor; baris bermasalah dilewati.',
  selesai: 'Karyawan dari baris valid sudah ditambahkan.',
}

export function EmployeeImportPage() {
  const me = route.useRouteContext({ select: (context) => context.user })
  const scopeMissing = useScopeMissing()
  const includeSalary = createIncludesSalary(me)
  const fields = importFieldsFor(includeSalary)

  const [step, setStep] = useState<StepId>('unggah')
  const [file, setFile] = useState<CsvFile | null>(null)
  // Pemetaan disimpan per nama kolom agar unggah ulang file perbaikan tetap memakainya.
  const [mapping, setMapping] = useState<ColumnMapping>({})
  const headingRef = useRef<HTMLHeadingElement>(null)
  const firstRender = useRef(true)

  useEffect(() => {
    if (firstRender.current) {
      firstRender.current = false
      return
    }
    headingRef.current?.focus()
  }, [step])

  const index = STEPS.findIndex((item) => item.id === step)
  const current = STEPS[index] ?? STEPS[0]

  const header = (
    <>
      <Link
        to="/karyawan"
        className="inline-flex items-center gap-1.5 self-start rounded-sm text-table font-semibold text-brand-600 hover:text-brand-700"
      >
        <ArrowLeft aria-hidden="true" className="size-4" />
        Kembali ke daftar karyawan
      </Link>
      <PageHeader
        title="Impor karyawan"
        description={
          includeSalary
            ? 'Tambah banyak karyawan sekaligus dari file CSV.'
            : 'Tambah banyak karyawan sekaligus dari file CSV. Gaji diisi oleh Payroll Admin setelah impor.'
        }
      />
    </>
  )

  if (scopeMissing) {
    return (
      <div className="flex min-w-0 flex-col gap-4">
        {header}
        <ScopeNotSetNotice />
      </div>
    )
  }

  return (
    <div className="flex min-w-0 flex-col gap-4">
      {header}
      <Stepper
        steps={STEPS}
        current={index}
        label="Langkah impor karyawan"
        description={DESCRIPTIONS[step]}
      />
      <h2 ref={headingRef} tabIndex={-1} className="text-title-2 text-ink outline-none">
        {current.label}
      </h2>
      {step === 'unggah' ? (
        <UploadStep
          fields={fields}
          includeSalary={includeSalary}
          onLoaded={(loaded) => {
            setFile(loaded)
            setMapping((previous) => autoMatch(loaded.headers, fields, previous))
            setStep('petakan')
          }}
        />
      ) : null}
      {step === 'petakan' && file ? (
        <MappingStep
          file={file}
          fields={fields}
          includeSalary={includeSalary}
          mapping={mapping}
          onChange={setMapping}
          onBack={() => {
            setStep('unggah')
          }}
          onSubmit={() => {
            setStep('periksa')
          }}
        />
      ) : null}
    </div>
  )
}
