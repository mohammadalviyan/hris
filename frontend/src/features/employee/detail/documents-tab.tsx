import { useQuery, useQueryClient } from '@tanstack/react-query'
import { FileText, Trash2, Upload } from 'lucide-react'
import { useState } from 'react'
import { z } from 'zod'

import { ConfirmDialog } from '@/components/confirm-dialog'
import { FormField, SelectField, TextField } from '@/components/form/form'
import { useAppForm } from '@/components/form/form-utils'
import { useToast } from '@/components/toast-context'
import { Button } from '@/components/ui/button'
import { formatDate } from '@/lib/format'
import { cn } from '@/lib/utils'

import { QueryContent, Section } from './detail-ui'
import { DownloadButton } from './download-button'
import { isDocumentContentType, MAX_DOCUMENT_BYTES, uploadDocument } from './document-upload'
import {
  employeeClient,
  type EmployeeDetail,
  type EmployeeDocument,
  type DocumentType,
} from './employee-api'
import { DOCUMENT_TYPE_LABELS, formatFileSize } from './employee-labels'
import { documentsQuery, employeeDetailKeys } from './employee-queries'
import { FormPanel } from './form-panel'

const DOCUMENT_TYPES = Object.keys(DOCUMENT_TYPE_LABELS) as [DocumentType, ...DocumentType[]]

/**
 * Tab Dokumen (hanya Super Admin dan HR Admin; `access.view_documents`, keputusan #19). Unduh
 * lewat URL presigned yang tercatat di log audit; unggah lewat tiket presigned.
 */
export function DocumentsTab({ employee }: { readonly employee: EmployeeDetail }) {
  const documents = useQuery(documentsQuery(employee.id))
  const [uploading, setUploading] = useState(false)
  const canManage = employee.access.edit && employee.access.view_documents

  const uploadButton = canManage ? (
    <Button
      onClick={() => {
        setUploading(true)
      }}
    >
      <Upload aria-hidden="true" />
      Unggah dokumen
    </Button>
  ) : null

  return (
    <>
      <Section
        title="Dokumen"
        description="KTP, KK, NPWP, ijazah, sertifikat, dan dokumen pribadi lain. PDF, JPG, atau PNG, paling besar 10 MB."
        actions={uploadButton}
      >
        <QueryContent
          query={documents}
          label="Memuat dokumen"
          isEmpty={(rows) => rows.length === 0}
          empty={{
            title: 'Belum ada dokumen',
            description: canManage
              ? 'Unggah KTP, KK, NPWP, atau dokumen lain karyawan ini.'
              : undefined,
          }}
        >
          {(rows) => (
            <ul aria-label="Daftar dokumen" className="flex flex-col gap-3">
              {rows.map((document) => (
                <DocumentRow
                  key={document.id}
                  employeeId={employee.id}
                  document={document}
                  canDelete={canManage}
                />
              ))}
            </ul>
          )}
        </QueryContent>
      </Section>
      {canManage ? (
        <UploadPanel
          employee={employee}
          open={uploading}
          onClose={() => {
            setUploading(false)
          }}
        />
      ) : null}
    </>
  )
}

function DocumentRow({
  employeeId,
  document,
  canDelete,
}: {
  readonly employeeId: string
  readonly document: EmployeeDocument
  readonly canDelete: boolean
}) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const typeLabel = DOCUMENT_TYPE_LABELS[document.type]
  const details = [
    formatFileSize(document.size_bytes),
    `diunggah ${formatDate(document.created_at)}`,
    document.expires_at ? `berlaku sampai ${formatDate(document.expires_at)}` : null,
  ].filter(Boolean)

  return (
    <li className="flex min-w-0 flex-wrap items-start justify-between gap-3 rounded-md border border-line px-3.5 py-3">
      <div className="flex min-w-0 flex-[1_1_200px] items-start gap-3">
        <FileText aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-ink-muted" />
        <div className="flex min-w-0 flex-col gap-0.5">
          <p className="text-body font-semibold text-ink">{typeLabel}</p>
          <p className="text-table break-all text-ink">{document.file_name}</p>
          <p className="text-caption text-ink-muted">{details.join(' · ')}</p>
        </div>
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <DownloadButton
          label="Unduh"
          accessibleLabel={`Unduh ${typeLabel} ${document.file_name}`}
          getUrl={() => employeeClient.documentDownload(employeeId, document.id)}
        />
        {canDelete ? (
          <ConfirmDialog
            trigger={
              <Button
                size="sm"
                variant="ghost"
                aria-label={`Hapus ${typeLabel} ${document.file_name}`}
              >
                <Trash2 aria-hidden="true" />
                Hapus
              </Button>
            }
            title={`Hapus ${typeLabel}?`}
            description={`${document.file_name} dihapus dari data karyawan dan tidak bisa diunduh lagi.`}
            confirmLabel="Hapus dokumen"
            onConfirm={async () => {
              await employeeClient.deleteDocument(employeeId, document.id)
              await queryClient.invalidateQueries({
                queryKey: employeeDetailKeys.part(employeeId, 'documents'),
              })
              toast.show({ message: `${typeLabel} dihapus`, tone: 'success' })
            }}
          />
        ) : null}
      </div>
    </li>
  )
}

const uploadSchema = z.object({
  type: z.enum(DOCUMENT_TYPES, { error: 'Pilih jenis dokumen.' }),
  file: z.custom<FileList | undefined>().transform((files, ctx) => {
    const file = files?.[0]
    const fail = (message: string) => {
      ctx.issues.push({ code: 'custom', message, input: files })
      return z.NEVER
    }
    if (!file) return fail('Pilih file dokumen.')
    if (!isDocumentContentType(file.type)) return fail('File harus PDF, JPG, atau PNG.')
    if (file.size > MAX_DOCUMENT_BYTES) {
      return fail(`Ukuran file ${formatFileSize(file.size)}; paling besar 10 MB.`)
    }
    return { file, contentType: file.type }
  }),
  expires_at: z.string(),
})

function UploadPanel({
  employee,
  open,
  onClose,
}: {
  readonly employee: EmployeeDetail
  readonly open: boolean
  readonly onClose: () => void
}) {
  const queryClient = useQueryClient()
  const toast = useToast()
  const form = useAppForm(uploadSchema, { expires_at: '' })

  const close = () => {
    form.reset()
    onClose()
  }

  return (
    <FormPanel
      open={open}
      onClose={close}
      title="Unggah dokumen"
      description={`Dokumen pribadi ${employee.full_name}. Hanya Super Admin dan HR Admin yang bisa melihatnya.`}
      submitLabel="Unggah dokumen"
      form={form}
      onSave={async (values) => {
        await uploadDocument({
          employeeId: employee.id,
          type: values.type,
          file: values.file.file,
          contentType: values.file.contentType,
          expiresAt: values.expires_at === '' ? undefined : values.expires_at,
        })
        await queryClient.invalidateQueries({
          queryKey: employeeDetailKeys.part(employee.id, 'documents'),
        })
        toast.show({ message: `${DOCUMENT_TYPE_LABELS[values.type]} diunggah`, tone: 'success' })
        close()
      }}
    >
      <SelectField
        name="type"
        label="Jenis dokumen"
        required
        placeholder="Pilih jenis dokumen"
        options={DOCUMENT_TYPES.map((value) => ({ value, label: DOCUMENT_TYPE_LABELS[value] }))}
      />
      <FormField name="file" label="File" required hint="PDF, JPG, atau PNG, paling besar 10 MB.">
        {(control) => (
          <input
            {...control}
            type="file"
            accept=".pdf,.jpg,.jpeg,.png,application/pdf,image/jpeg,image/png"
            className={cn(
              'w-full min-w-0 cursor-pointer rounded-md border border-input bg-surface px-3 py-2 text-sm text-ink',
              'file:mr-3 file:cursor-pointer file:rounded-sm file:border-0 file:bg-surface-page file:px-2 file:py-1 file:text-sm file:font-semibold',
              'aria-invalid:border-2 aria-invalid:border-status-merah-fg',
            )}
          />
        )}
      </FormField>
      <TextField
        name="expires_at"
        label="Berlaku sampai"
        type="date"
        hint="Isi untuk dokumen yang punya masa berlaku, mis. sertifikat. Kosongkan bila tidak ada."
      />
    </FormPanel>
  )
}
