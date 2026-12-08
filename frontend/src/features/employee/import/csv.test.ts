import { CsvParseError, csvCell, detectDelimiter, parseCsv, templateCsv, toCsv } from './csv'

describe('parseCsv', () => {
  it('membaca kutip, kutip ganda, baris baru di dalam sel, dan CRLF', () => {
    const text = 'Nama,Alamat\r\n"Rina ""Kiki"" Kartika","Jl. Merdeka 1,\nBandung"\r\nBudi,\r\n'
    expect(parseCsv(text).rows).toEqual([
      ['Nama', 'Alamat'],
      ['Rina "Kiki" Kartika', 'Jl. Merdeka 1,\nBandung'],
      ['Budi', ''],
    ])
  })

  it('membuang BOM dan baris kosong di akhir', () => {
    expect(parseCsv('﻿a,b\n1,2\n\n,\n').rows).toEqual([
      ['a', 'b'],
      ['1', '2'],
    ])
  })

  it('mengenali titik koma dari Excel berbahasa Indonesia', () => {
    expect(detectDelimiter('Nama;Gaji\n"A, B";1')).toBe(';')
    expect(detectDelimiter('"a;b",c')).toBe(',')
    const parsed = parseCsv('Nama;Alamat\nRina;"Jl. A, No. 1"')
    expect(parsed.delimiter).toBe(';')
    expect(parsed.rows[1]).toEqual(['Rina', 'Jl. A, No. 1'])
  })

  it('menolak kutip yang tidak ditutup dengan nomor barisnya', () => {
    expect(() => parseCsv('a,b\n1,"2\n3,4')).toThrow(CsvParseError)
    expect(() => parseCsv('a,b\n1,"2\n3,4')).toThrow('Baris 2: tanda kutip tidak ditutup.')
  })
})

describe('csvCell dan toCsv', () => {
  it.each([
    ['=HYPERLINK("http://x")', `"'=HYPERLINK(""http://x"")"`],
    ['+6281200000000', "'+6281200000000"],
    ['-5000', "'-5000"],
    ['@SUM(A1)', "'@SUM(A1)"],
    ['\tcmd', "'\tcmd"],
  ])('sel %j yang dibaca sebagai rumus diberi awalan kutip', (input, expected) => {
    expect(csvCell(input)).toBe(expected)
  })

  it('mengutip sel berisi koma, kutip, atau baris baru', () => {
    expect(csvCell('a,b')).toBe('"a,b"')
    expect(csvCell('a"b')).toBe('"a""b"')
    expect(csvCell('a\nb')).toBe('"a\nb"')
    expect(csvCell('3174********0012')).toBe('3174********0012')
  })

  it('file CSV diawali BOM UTF-8 dengan baris CRLF', () => {
    const content = toCsv([
      ['Nama', 'Status'],
      ['Rina', '=1+1'],
    ])
    expect(content.startsWith('﻿')).toBe(true)
    expect(content).toBe("﻿Nama,Status\r\nRina,'=1+1\r\n")
    // Hasilnya bisa dibaca ulang.
    expect(parseCsv(content).rows).toEqual([
      ['Nama', 'Status'],
      ['Rina', "'=1+1"],
    ])
  })
})

describe('templateCsv', () => {
  it('judul kolom dipisah titik koma, dengan BOM', () => {
    expect(templateCsv(['Nama lengkap', 'NIK'])).toBe('\uFEFFNama lengkap;NIK\r\n')
  })
})
