/**
 * Unggah dokumen karyawan tiga langkah (`docs/04-api.md#karyawan`): minta tiket PUT presigned,
 * kirim file langsung ke object storage, lalu catat dokumen dengan `object_key`.
 */
import { ApiError } from '@/api/client'
import { isNetworkError } from '@/lib/errors'

import {
  employeeClient,
  type DocumentType,
  putToStorage,
  StorageUploadError,
  type UploadRequest,
} from './employee-api'

export const DOCUMENT_CONTENT_TYPES = ['application/pdf', 'image/jpeg', 'image/png'] as const
export type DocumentContentType = UploadRequest['content_type']

/** Batas ukuran dokumen dari kontrak: 10 MiB. */
export const MAX_DOCUMENT_BYTES = 10 * 1024 * 1024

export function isDocumentContentType(value: string): value is DocumentContentType {
  return (DOCUMENT_CONTENT_TYPES as readonly string[]).includes(value)
}

/** Field form yang menerima error unggah apa pun langkahnya. */
const FILE_FIELD = 'file'
/** Field kontrak yang sebenarnya berarti file yang dipilih. */
const FILE_FIELDS = new Set(['object_key', 'file_name', 'content_type', 'size_bytes'])

/** Error 422 tiruan agar pesan tampil di bawah field File (lewat `applyServerErrors`). */
function fileFieldError(message: string, status = 422, cause?: unknown): ApiError {
  return new ApiError(
    status,
    {
      type: 'urn:hris:problem:validation',
      title: 'Unggah gagal',
      status,
      errors: [{ field: FILE_FIELD, code: 'invalid', message }],
    },
    { cause },
  )
}

/** Petakan error langkah mana pun ke pesan di field File; error lain diteruskan. */
function toFileError(error: unknown): unknown {
  if (error instanceof StorageUploadError || isNetworkError(error)) {
    return fileFieldError(
      'File belum terkirim ke penyimpanan. Periksa koneksi Anda, lalu unggah lagi.',
      422,
      error,
    )
  }
  if (error instanceof ApiError && error.status === 503) {
    return fileFieldError(
      'Penyimpanan file belum tersedia. Hubungi admin sistem perusahaan Anda.',
      503,
      error,
    )
  }
  if (error instanceof ApiError && error.status === 422) {
    const fileErrors = error.fieldErrors.filter((item) => FILE_FIELDS.has(item.field))
    if (fileErrors.length > 0) {
      return new ApiError(
        422,
        {
          ...(error.problem ?? {
            type: 'urn:hris:problem:validation',
            title: 'Unggah gagal',
            status: 422,
          }),
          errors: error.fieldErrors.map((item) =>
            FILE_FIELDS.has(item.field) ? { ...item, field: FILE_FIELD } : item,
          ),
        },
        { cause: error },
      )
    }
  }
  return error
}

export interface DocumentUpload {
  readonly employeeId: string
  readonly type: DocumentType
  readonly file: File
  readonly contentType: DocumentContentType
  readonly expiresAt?: string | undefined
}

export async function uploadDocument(upload: DocumentUpload) {
  try {
    const ticket = await employeeClient.uploadTicket(upload.employeeId, {
      purpose: 'document',
      file_name: upload.file.name,
      content_type: upload.contentType,
      size_bytes: upload.file.size,
    })
    await putToStorage(ticket, upload.file)
    return await employeeClient.createDocument(upload.employeeId, {
      type: upload.type,
      object_key: ticket.object_key,
      expires_at: upload.expiresAt,
    })
  } catch (error) {
    throw toFileError(error)
  }
}
