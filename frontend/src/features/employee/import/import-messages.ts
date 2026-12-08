/**
 * Pesan Indonesia untuk error impor karyawan: error per sel (`EmployeeImportRow.errors`), error
 * file saat unggah, dan error pemetaan. Kode stabil dari kontrak; kode yang belum dikenal memakai
 * pesan server.
 */
import { ApiError, type FieldError } from '@/api/client'
import { describeError } from '@/lib/errors'

import type { ImportTemplateColumn } from './import-api'

const formatter = new Intl.NumberFormat('id-ID')

/** Teks untuk satu error sel. `column` = kolom template sel itu (label dan format). */
export function cellErrorMessage(error: FieldError, column?: ImportTemplateColumn): string {
  const label = column?.header ?? 'Nilai ini'
  switch (error.code) {
    case 'required':
      return 'Wajib diisi.'
    case 'too_long':
      return 'Terlalu panjang.'
    case 'invalid_format':
      return column ? `Format tidak sesuai. Gunakan: ${column.format}.` : 'Format tidak sesuai.'
    case 'invalid_enum':
      return column ? `Nilai tidak dikenali. Pilihan: ${column.format}.` : 'Nilai tidak dikenali.'
    case 'duplicate':
      return `${label} sudah dipakai karyawan lain.`
    case 'duplicate_in_file':
      return `${label} sama dengan baris lain di file ini.`
    case 'not_found':
      return error.field === 'manager_employee_number'
        ? 'Tidak ada karyawan dengan nomor ini, di data maupun di file ini.'
        : `${label} tidak ditemukan. Tulis nama persis seperti di Organisasi.`
    case 'ambiguous':
      return `Nama ini cocok dengan lebih dari satu ${label.toLowerCase()}. Tulis nama lengkapnya.`
    case 'out_of_scope':
      return 'Di luar lingkup data Anda.'
    case 'nik_mangled':
      return 'NIK rusak oleh Excel (notasi ilmiah atau digit akhir jadi 0). Format kolom NIK sebagai Teks, lalu ketik ulang.'
    case 'manager_invalid':
      return 'Baris atasan di file ini bermasalah, jadi atasan belum bisa ditautkan.'
    case 'below_min_wage':
      return 'Di bawah upah minimum cabang. Isi kolom alasan di bawah upah minimum.'
    case 'save_failed':
      return error.message.trim() === '' ? 'Gagal disimpan.' : `Gagal disimpan. ${error.message}`
    default:
      // `invalid` dan kode baru: pesan server sudah berbahasa Indonesia dan spesifik.
      return error.message.trim() === '' ? 'Nilai tidak valid.' : error.message
  }
}

/** Pesan saat unggah file ditolak, dengan cara memperbaikinya. */
export function uploadErrorMessage(
  error: unknown,
  fileName: string,
  limits: { maxBytes: number; maxRows: number },
): string {
  const size = formatBytes(limits.maxBytes)
  const rows = formatter.format(limits.maxRows)
  if (error instanceof ApiError) {
    if (error.status === 413) {
      return `${fileName} lebih besar dari ${size}. Bagi data menjadi beberapa file.`
    }
    if (error.status === 409) {
      return 'Anda sudah punya 5 impor yang belum selesai. Impor yang belum di-commit terhapus otomatis 24 jam setelah diunggah; coba lagi nanti.'
    }
    const fileError = error.fieldErrors.find((item) => item.field === 'file')
    if (error.status === 422 && fileError) {
      switch (fileError.code) {
        case 'too_large':
          return `${fileName} melebihi ${size} atau ${rows} baris data. Bagi menjadi beberapa file.`
        case 'required':
          return `${fileName} kosong atau hanya berisi nama kolom. Isi data karyawan mulai baris 2.`
        case 'invalid_format':
          return `${fileName} tidak dapat dibaca. ${fileError.message} Simpan ulang dari Excel sebagai "CSV UTF-8".`
        default:
          return `${fileName} ditolak. ${fileError.message}`
      }
    }
  }
  return describeError(error).message
}

export function formatBytes(bytes: number): string {
  const mib = bytes / (1024 * 1024)
  return mib >= 1
    ? `${formatter.format(Math.round(mib * 10) / 10)} MB`
    : `${formatter.format(Math.round(bytes / 1024))} KB`
}
