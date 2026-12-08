/**
 * CSV untuk impor karyawan (K04): membaca file unggahan dan menulis laporan hasil. Semua berjalan
 * di memori tab; isi file tidak pernah disimpan ke Web Storage.
 */

export type CsvDelimiter = ',' | ';'

export interface ParsedCsv {
  readonly delimiter: CsvDelimiter
  /** Semua baris, termasuk baris judul kolom. Baris kosong total di akhir file dibuang. */
  readonly rows: readonly (readonly string[])[]
}

export class CsvParseError extends Error {
  /** Nomor baris di file (1 = baris pertama). */
  readonly line: number

  constructor(message: string, line: number) {
    super(message)
    this.name = 'CsvParseError'
    this.line = line
  }
}

const BOM = '﻿'

/**
 * Pemisah dari baris pertama: koma, atau titik koma bila lebih banyak (Excel berbahasa Indonesia
 * menyimpan CSV dengan titik koma). Tanda kutip di baris itu dilewati.
 */
export function detectDelimiter(text: string): CsvDelimiter {
  let commas = 0
  let semicolons = 0
  let quoted = false
  for (const char of text) {
    if (char === '"') quoted = !quoted
    else if (!quoted && (char === '\n' || char === '\r')) break
    else if (!quoted && char === ',') commas += 1
    else if (!quoted && char === ';') semicolons += 1
  }
  return semicolons > commas ? ';' : ','
}

/** Parser RFC 4180: kutip ganda, `""` di dalam kutip, baris baru di dalam sel, CRLF atau LF. */
export function parseCsv(input: string, delimiter?: CsvDelimiter): ParsedCsv {
  const text = input.startsWith(BOM) ? input.slice(1) : input
  const sep = delimiter ?? detectDelimiter(text)
  const rows: string[][] = []
  let row: string[] = []
  let cell = ''
  let quoted = false
  let line = 1
  let quoteStartLine = 1
  let index = 0

  const endCell = () => {
    row.push(cell)
    cell = ''
  }
  const endRow = () => {
    endCell()
    rows.push(row)
    row = []
  }

  while (index < text.length) {
    const char = text.charAt(index)
    if (quoted) {
      if (char === '"') {
        if (text.charAt(index + 1) === '"') {
          cell += '"'
          index += 2
          continue
        }
        quoted = false
        const after = text.charAt(index + 1)
        if (after !== '' && after !== sep && after !== '\n' && after !== '\r') {
          throw new CsvParseError(
            `Baris ${String(line)}: ada teks setelah tanda kutip penutup.`,
            line,
          )
        }
      } else {
        if (char === '\n') line += 1
        cell += char
      }
      index += 1
      continue
    }
    if (char === '"' && cell === '') {
      quoted = true
      quoteStartLine = line
    } else if (char === sep) {
      endCell()
    } else if (char === '\r' || char === '\n') {
      endRow()
      if (char === '\r' && text.charAt(index + 1) === '\n') index += 1
      line += 1
    } else {
      cell += char
    }
    index += 1
  }
  if (quoted) {
    throw new CsvParseError(
      `Baris ${String(quoteStartLine)}: tanda kutip tidak ditutup.`,
      quoteStartLine,
    )
  }
  if (cell !== '' || row.length > 0) endRow()

  while (rows.length > 0 && isBlankRow(rows[rows.length - 1] ?? [])) rows.pop()
  return { delimiter: sep, rows }
}

export function isBlankRow(row: readonly string[]): boolean {
  return row.every((cell) => cell.trim() === '')
}

/** Awal sel yang dibaca Excel/Sheets sebagai rumus (CSV/formula injection, OWASP). */
const FORMULA_START = /^[=+\-@\t\r]/

/**
 * Satu sel CSV aman untuk dibuka di spreadsheet: sel yang diawali `=`, `+`, `-`, `@`, tab, atau CR
 * diberi awalan `'` agar tidak dijalankan sebagai rumus; sel berisi pemisah, kutip, atau baris
 * baru dikutip.
 */
export function csvCell(value: string, delimiter: CsvDelimiter = ','): string {
  const safe = FORMULA_START.test(value) ? `'${value}` : value
  return safe.includes(delimiter) ||
    safe.includes('"') ||
    safe.includes('\n') ||
    safe.includes('\r')
    ? `"${safe.replaceAll('"', '""')}"`
    : safe
}

/** File CSV utuh: BOM UTF-8 (agar Excel membaca huruf non-ASCII dengan benar) dan baris CRLF. */
export function toCsv(rows: readonly (readonly string[])[], delimiter: CsvDelimiter = ','): string {
  return (
    BOM +
    rows.map((row) => row.map((cell) => csvCell(cell, delimiter)).join(delimiter)).join('\r\n') +
    '\r\n'
  )
}

/** Unduh teks CSV yang dibuat di browser (template, laporan hasil). */
export function downloadCsv(filename: string, content: string): void {
  const blob = new Blob([content], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const link = document.createElement('a')
  link.href = url
  link.download = filename
  document.body.append(link)
  link.click()
  link.remove()
  // Beri waktu browser memulai unduhan sebelum URL dilepas.
  setTimeout(() => {
    URL.revokeObjectURL(url)
  }, 1000)
}

/**
 * Template impor: satu baris judul kolom dari server, dipisah titik koma (pemisah daftar Excel
 * berbahasa Indonesia), UTF-8 dengan BOM.
 */
export function templateCsv(headers: readonly string[]): string {
  return toCsv([headers], ';')
}
