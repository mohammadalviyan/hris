/**
 * K04 langkah 1: pilih atau tarik file CSV. Batas file, kolom wajib, dan template (dari
 * `GET /employees/imports/template`) tampil sebelum pengguna memilih file.
 */
import { Download, FileUp, LoaderCircle } from 'lucide-react'
import { type DragEvent, useId, useRef, useState } from 'react'

import { Banner } from '@/components/banner'
import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import { downloadCsv, templateCsv } from './csv'
import type { ImportTemplate } from './import-api'
import { formatBytes } from './import-messages'
import { checkFile } from './local-file'

const TEMPLATE_NAME = 'template-impor-karyawan.csv'
const formatter = new Intl.NumberFormat('id-ID')

export function UploadStep({
  template,
  includeSalary,
  uploading,
  error,
  replacing,
  onFile,
  onCancelReplace,
}: {
  readonly template: ImportTemplate
  readonly includeSalary: boolean
  readonly uploading: boolean
  /** Penolakan file terakhir (lokal atau server). */
  readonly error: string | null
  /** Nama file impor yang sedang berjalan bila pengguna mengganti file. */
  readonly replacing: string | null
  readonly onFile: (file: File) => void
  readonly onCancelReplace: () => void
}) {
  const inputRef = useRef<HTMLInputElement>(null)
  const [localError, setLocalError] = useState<string | null>(null)
  const [dragging, setDragging] = useState(false)
  const limitsId = useId()
  const templateId = useId()
  const shownError = localError ?? error

  const accept = (file: File | undefined) => {
    if (inputRef.current) inputRef.current.value = ''
    if (!file || uploading) return
    const problem = checkFile(file, template.max_bytes)
    setLocalError(problem)
    if (problem === null) onFile(file)
  }

  const onDrop = (event: DragEvent<HTMLDivElement>) => {
    event.preventDefault()
    setDragging(false)
    accept(event.dataTransfer.files[0])
  }

  const required = template.columns.filter((column) => column.required)

  return (
    <div className="flex flex-col gap-4">
      {replacing ? (
        <Banner
          tone="info"
          title="Mengganti file"
          action={
            <Button size="sm" variant="outline" onClick={onCancelReplace}>
              Kembali ke {replacing}
            </Button>
          }
        >
          Unggah file perbaikan. Pemetaan kolom dari {replacing} dipakai lagi untuk kolom yang
          judulnya sama.
        </Banner>
      ) : null}
      {shownError ? (
        <Banner tone="error" title="File belum bisa dipakai">
          {shownError}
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
          aria-busy={uploading || undefined}
          onClick={() => {
            if (!uploading) inputRef.current?.click()
          }}
        >
          {uploading ? (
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
            accept(event.target.files?.[0])
          }}
        />
        <p aria-live="polite" className="text-caption text-ink-muted">
          {uploading ? 'Mengunggah dan memeriksa file…' : ''}
        </p>
        <ul
          id={limitsId}
          className="flex max-w-xl list-disc flex-col gap-1 pl-5 text-left text-table text-ink-muted"
        >
          <li>File CSV (UTF-8), pemisah koma atau titik koma.</li>
          <li>
            Paling besar {formatBytes(template.max_bytes)} dan {formatter.format(template.max_rows)}{' '}
            baris data per file.
          </li>
          <li>
            Baris pertama berisi nama kolom. Kolom wajib:{' '}
            {required.map((column) => column.header).join(', ')}.
          </li>
          {includeSalary ? null : (
            <li>Kolom gaji di file diabaikan; gaji diisi oleh Payroll Admin.</li>
          )}
        </ul>
      </div>

      <section
        aria-labelledby={templateId}
        className="flex flex-col gap-3 rounded-lg border border-line bg-surface p-4 shadow-card"
      >
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="flex min-w-0 flex-[1_1_240px] flex-col gap-1">
            <h2 id={templateId} className="text-title-2 text-ink">
              Template CSV
            </h2>
            <p className="text-table text-ink-muted">
              Berisi baris nama kolom saja. Isi satu karyawan per baris mulai baris 2. Di Excel,
              format kolom NIK, NPWP, dan rekening sebagai Teks agar digitnya tidak berubah.
            </p>
          </div>
          <Button
            variant="outline"
            onClick={() => {
              downloadCsv(
                TEMPLATE_NAME,
                templateCsv(template.columns.map((column) => column.header)),
              )
            }}
          >
            <Download aria-hidden="true" />
            Unduh template CSV
          </Button>
        </div>
        <details className="text-table">
          <summary className="cursor-pointer rounded-sm font-semibold text-brand-600 hover:text-brand-700">
            Lihat panduan kolom
          </summary>
          <div
            role="region"
            aria-label="Panduan kolom"
            tabIndex={0}
            className="relative mt-3 overflow-x-auto rounded-md border border-line"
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
                {template.columns.map((column) => (
                  <tr key={column.field} className="border-t border-line">
                    <th scope="row" className="px-3 py-2 font-semibold text-ink">
                      {column.header}
                    </th>
                    <td className="px-3 py-2">{column.required ? 'Wajib' : 'Opsional'}</td>
                    <td className="px-3 py-2 text-ink-muted">{column.format}</td>
                    <td className="px-3 py-2 font-mono text-ink-muted">{column.example}</td>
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
