/**
 * Pemeriksaan file sebelum unggah (jenis, ukuran) dan pratinjau isi untuk contoh nilai di layar
 * pemetaan. Validasi isi file sepenuhnya di server; pratinjau hanya di memori tab.
 */
import { isBlankRow, parseCsv } from './csv'
import type { LocalPreview } from './import-mapping'
import { formatBytes } from './import-messages'

/** Pratinjau cukup beberapa baris pertama untuk mencari contoh nilai tiap kolom. */
const PREVIEW_ROWS = 50

/** Pesan bila file tidak layak diunggah, atau `null`. */
export function checkFile(file: File, maxBytes: number): string | null {
  if (!/\.csv$/i.test(file.name)) {
    return `${file.name} bukan file CSV. Simpan file dari Excel sebagai "CSV UTF-8", lalu unggah lagi.`
  }
  if (file.size === 0) return `${file.name} kosong.`
  if (file.size > maxBytes) {
    return `${file.name} lebih besar dari ${formatBytes(maxBytes)}. Bagi data menjadi beberapa file, lalu unggah satu per satu.`
  }
  return null
}

function readText(file: File): Promise<string> {
  if (typeof file.text === 'function') return file.text()
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => {
      resolve(typeof reader.result === 'string' ? reader.result : '')
    }
    reader.onerror = () => {
      reject(reader.error ?? new Error('read failed'))
    }
    reader.readAsText(file)
  })
}

/** Baris data pertama file (tanpa judul dan baris kosong); `null` bila tidak terbaca. */
export async function readPreview(file: File): Promise<LocalPreview | null> {
  try {
    const { rows } = parseCsv(await readText(file))
    return {
      rows: rows
        .slice(1)
        .filter((row) => !isBlankRow(row))
        .slice(0, PREVIEW_ROWS),
    }
  } catch {
    // Server memberi pesan yang tepat bila file memang rusak.
    return null
  }
}
