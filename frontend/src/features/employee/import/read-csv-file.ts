/**
 * Membaca file CSV yang dipilih pengguna dan memeriksa batasnya sebelum ada yang dikirim ke
 * server. Hasilnya hanya di memori tab.
 */
import { CsvParseError, isBlankRow, parseCsv } from './csv'

/** Batas file impor; ditulis di layar unggah sebelum pengguna memilih file. */
export const MAX_IMPORT_BYTES = 1024 * 1024
export const MAX_IMPORT_ROWS = 1000

export interface CsvFile {
  readonly name: string
  readonly size: number
  readonly headers: readonly string[]
  /** Baris data tanpa baris judul dan tanpa baris kosong. */
  readonly rows: readonly (readonly string[])[]
  /** Nomor baris di file untuk tiap baris data (baris judul = 1). */
  readonly lines: readonly number[]
  /** File bukan UTF-8 dan dibaca sebagai Windows-1252 (CSV lama dari Excel). */
  readonly legacyEncoding: boolean
}

export class CsvFileError extends Error {
  constructor(message: string) {
    super(message)
    this.name = 'CsvFileError'
  }
}

const formatter = new Intl.NumberFormat('id-ID')

function decode(buffer: ArrayBuffer): { text: string; legacy: boolean } {
  try {
    return { text: new TextDecoder('utf-8', { fatal: true }).decode(buffer), legacy: false }
  } catch {
    return { text: new TextDecoder('windows-1252').decode(buffer), legacy: true }
  }
}

function readBuffer(file: File): Promise<ArrayBuffer> {
  // `Blob.arrayBuffer` belum ada di semua lingkungan test; FileReader ada di semua browser.
  if (typeof file.arrayBuffer === 'function') return file.arrayBuffer()
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      resolve(reader.result as ArrayBuffer)
    }
    reader.onerror = () => {
      reject(reader.error ?? new Error('read failed'))
    }
    reader.readAsArrayBuffer(file)
  })
}

export async function readCsvFile(file: File): Promise<CsvFile> {
  if (!/\.csv$/i.test(file.name)) {
    throw new CsvFileError(
      `${file.name} bukan file CSV. Simpan file dari Excel sebagai "CSV UTF-8", lalu unggah lagi.`,
    )
  }
  if (file.size > MAX_IMPORT_BYTES) {
    throw new CsvFileError(
      `${file.name} lebih besar dari 1 MB. Bagi data menjadi beberapa file, lalu unggah satu per satu.`,
    )
  }
  if (file.size === 0) throw new CsvFileError(`${file.name} kosong.`)

  const { text, legacy } = decode(await readBuffer(file))
  let rows
  try {
    rows = parseCsv(text).rows
  } catch (error) {
    if (error instanceof CsvParseError) {
      throw new CsvFileError(`${file.name} tidak dapat dibaca. ${error.message}`)
    }
    throw error
  }

  const [headerRow, ...dataRows] = rows
  const headers = (headerRow ?? []).map((header) => header.trim())
  if (headers.every((header) => header === '')) {
    throw new CsvFileError(`${file.name} kosong. Baris pertama harus berisi nama kolom.`)
  }
  const seen = new Set<string>()
  for (const header of headers) {
    const key = header.toLowerCase()
    if (key !== '' && seen.has(key)) {
      throw new CsvFileError(
        `Nama kolom "${header}" muncul dua kali di baris pertama. Beri nama yang berbeda, lalu unggah lagi.`,
      )
    }
    seen.add(key)
  }

  const kept: (readonly string[])[] = []
  const lines: number[] = []
  dataRows.forEach((row, index) => {
    if (isBlankRow(row)) return
    kept.push(row)
    lines.push(index + 2)
  })
  if (kept.length === 0) {
    throw new CsvFileError(`${file.name} hanya berisi nama kolom. Isi data karyawan mulai baris 2.`)
  }
  if (kept.length > MAX_IMPORT_ROWS) {
    throw new CsvFileError(
      `${file.name} berisi ${formatter.format(kept.length)} baris data; paling banyak ${formatter.format(MAX_IMPORT_ROWS)} baris per file. Bagi menjadi beberapa file.`,
    )
  }
  return {
    name: file.name,
    size: file.size,
    headers,
    rows: kept,
    lines,
    legacyEncoding: legacy,
  }
}
