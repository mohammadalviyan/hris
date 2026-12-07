/**
 * K04 langkah 1: pilih atau tarik file CSV, dengan batas file dan template di layar sebelum
 * pengguna memilih file.
 */
import { Download, FileUp, LoaderCircle } from 'lucide-react'
import { type DragEvent, useId, useRef, useState } from 'react'

import { Banner } from '@/components/banner'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import { downloadCsv, toCsv } from './csv'
import type { ImportField } from './import-fields'
import { templateRows } from './import-fields'
import { type CsvFile, CsvFileError, MAX_IMPORT_ROWS, readCsvFile } from './read-csv-file'

const TEMPLATE_NAME = 'template-impor-karyawan.csv'
const formatter = new Intl.NumberFormat('id-ID')

export function UploadStep({
  fields,
  includeSalary,
  onLoaded,
}: {
  readonly fields: readonly ImportField[]
  readonly includeSalary: boolean
  readonly onLoaded: (file: CsvFile) => void
}) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [reading, setReading] = useState(false)
  const [error, setError] = useState<string | null>(null)
  const [dragging, setDragging] = useState(false)
  const limitsId = useId()

  const accept = async (file: File | undefined) => {
    if (!file || reading) return
    setReading(true)
    setError(null)
    try {
      onLoaded(await readCsvFile(file))
    } catch (caught) {
      setError(
        caught instanceof CsvFileError
          ? caught.message
          : `${file.name} tidak dapat dibaca. Coba pilih file lagi.`,
      )
    } finally {
      setReading(false)
      if (inputRef.current) inputRef.current.value = ''
    }
  }

  const onDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault()
    setDragging(false)
    void accept(event.dataTransfer.files[0])
  }

  const required = fields.filter((field) => field.required).map((field) => field.label)

  return (
    <div className="flex flex-col gap-4">
      {error ? (
        <Banner tone="error" title="File belum bisa dipakai">
          {error}
        </Banner>
      ) : null}
      <div
        data-dragging={dragging || undefined}
        onDragOver={(event) => {
          event.preventDefault()
          setDragging(true)
        }}
        onDragLeave={() => {
          setDragging(false)
        }}
        onDrop={onDrop}
        className={cn(
          'flex flex-col items-center gap-3 rounded-lg border-2 border-dashed border-line-strong bg-surface px-4 py-8 text-center',
          dragging && 'border-brand-600 bg-brand-50',
        )}
      >
        <span className="flex size-12 items-center justify-center rounded-full bg-surface-page text-ink-muted">
          <FileUp aria-hidden="true" className="size-6" />
        </span>
        <p className="text-body text-ink">Tarik file CSV ke sini, atau</p>
        <Button
          aria-describedby={limitsId}
          aria-busy={reading || undefined}
          onClick={() => {
            if (!reading) inputRef.current?.click()
          }}
        >
          {reading ? (
            <LoaderCircle aria-hidden="true" className="motion-safe:animate-spin" />
          ) : null}
          Pilih file CSV
        </Button>
        <input
          ref={inputRef}
          type="file"
          accept=".csv,text/csv"
          aria-label="File CSV karyawan"
          tabIndex={-1}
          className="sr-only"
          onChange={(event) => {
            void accept(event.target.files?.[0])
          }}
        />
        <p aria-live="polite" className="text-caption text-ink-muted">
          {reading ? 'Membaca file…' : ''}
        </p>
        <ul
          id={limitsId}
          className="flex max-w-xl list-disc flex-col gap-1 pl-5 text-left text-table text-ink-muted"
        >
          <li>File CSV (UTF-8), pemisah koma atau titik koma.</li>
          <li>Paling besar 1 MB dan {formatter.format(MAX_IMPORT_ROWS)} baris data per file.</li>
          <li>Baris pertama berisi nama kolom. Kolom wajib: {required.join(', ')}.</li>
          {includeSalary ? null : <li>Kolom gaji tidak diimpor; gaji diisi oleh Payroll Admin.</li>}
        </ul>
      </div>

      <section
        aria-labelledby={`${limitsId}-template`}
        className="flex flex-col gap-3 rounded-lg border border-line bg-surface p-4 shadow-card"
      >
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
            <h2 id={`${limitsId}-template`} className="text-title-2 text-ink">
              Template CSV
            </h2>
            <p className="text-table text-ink-muted">
              Berisi baris nama kolom saja. Isi satu karyawan per baris mulai baris 2. Kolom
              bertanda * wajib diisi.
            </p>
          </div>
          <Button
            variant="outline"
            onClick={() => {
              downloadCsv(TEMPLATE_NAME, toCsv(templateRows(fields)))
            }}
          >
            <Download aria-hidden="true" />
            Unduh template CSV
          </Button>
        </div>
        <details className="group text-table">
          <summary className="cursor-pointer rounded-sm font-semibold text-brand-600 hover:text-brand-700">
            Lihat panduan kolom
          </summary>
          <div
            role="region"
            aria-label="Panduan kolom"
            tabIndex={0}
            className="mt-3 overflow-x-auto rounded-md border border-line"
          >
            <table className="w-full min-w-[36rem] border-collapse text-left text-table">
              <thead className="bg-surface-page text-ink-muted">
                <tr>
                  <th scope="col" className="px-3 py-2 font-semibold">
                    Kolom
                  </th>
                  <th scope="col" className="px-3 py-2 font-semibold">
                    Wajib
                  </th>
                  <th scope="col" className="px-3 py-2 font-semibold">
                    Format
                  </th>
                  <th scope="col" className="px-3 py-2 font-semibold">
                    Contoh
                  </th>
                </tr>
              </thead>
              <tbody>
                {fields.map((field) => (
                  <tr key={field.key} className="border-t border-line">
                    <th scope="row" className="px-3 py-2 font-semibold text-ink">
                      {field.label}
                    </th>
                    <td className="px-3 py-2">{field.required ? 'Wajib' : 'Opsional'}</td>
                    <td className="px-3 py-2 text-ink-muted">{field.format}</td>
                    <td className="px-3 py-2 font-mono text-ink-muted">{field.example}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      </section>
    </div>
  )
}
