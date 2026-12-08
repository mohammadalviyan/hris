import {
  formatDate,
  formatDateTime,
  formatDateWithWeekday,
  formatLongDate,
  formatMonthYear,
  formatNumber,
  formatRupiah,
  formatRupiahCompact,
  formatTime,
  formatTimeWithZone,
  timeZoneAbbreviation,
  toRupiahBigInt,
} from './format'

describe('formatRupiah', () => {
  it.each([
    [12_500_000, 'Rp12.500.000'],
    ['12500000', 'Rp12.500.000'],
    [0, 'Rp0'],
    [999, 'Rp999'],
    [-1_500, '-Rp1.500'],
    // int64 besar tetap tepat (lebih dari Number.MAX_SAFE_INTEGER).
    ['9223372036854775807', 'Rp9.223.372.036.854.775.807'],
    [123_456_789_012n, 'Rp123.456.789.012'],
  ] as const)('%s → %s', (input, expected) => {
    expect(formatRupiah(input)).toBe(expected)
  })

  it('menolak nominal pecahan dan teks bukan angka', () => {
    expect(() => formatRupiah(12.5)).toThrow(RangeError)
    expect(() => formatRupiah('12.500')).toThrow(RangeError)
    expect(() => formatRupiah('1e6')).toThrow(RangeError)
    expect(() => toRupiahBigInt(Number.MAX_SAFE_INTEGER + 1)).toThrow(RangeError)
  })
})

describe('formatRupiahCompact', () => {
  it.each([
    [3_680_000_000, 'Rp3,68 M'],
    [412_300_000, 'Rp412,3 jt'],
    [5_000_000, 'Rp5 jt'],
    [3_675_000_000, 'Rp3,68 M'],
    [3_674_999_999, 'Rp3,67 M'],
    [999_950_000, 'Rp1 M'],
    ['2500000000000', 'Rp2,5 T'],
    [950_000, 'Rp950.000'],
    [999_999, 'Rp999.999'],
    [1_000_000, 'Rp1 jt'],
    [-412_300_000, '-Rp412,3 jt'],
    [1_234_500_000_000_000n, 'Rp1.234,5 T'],
  ] as const)('%s → %s', (input, expected) => {
    expect(formatRupiahCompact(input)).toBe(expected)
  })
})

describe('tanggal dan jam', () => {
  // 01:05 UTC = 08:05 WIB = 09:05 WITA = 10:05 WIT.
  const instant = '2026-12-04T01:05:00Z'

  it('tanggal pendek Indonesia', () => {
    expect(formatDate(instant)).toBe('4 Des 2026')
    expect(formatDate('2026-08-17')).toBe('17 Agu 2026')
    expect(formatDate(new Date('2026-03-14T00:00:00+07:00'))).toBe('14 Mar 2026')
  })

  it('tanggal mengikuti zona cabang di sekitar tengah malam', () => {
    // 16:30 UTC = 23:30 WIB (4 Des) = 01:30 WIT (5 Des).
    expect(formatDate('2026-12-04T16:30:00Z', 'Asia/Jakarta')).toBe('4 Des 2026')
    expect(formatDate('2026-12-04T16:30:00Z', 'Asia/Jayapura')).toBe('5 Des 2026')
  })

  it('tanggal YYYY-MM-DD tidak digeser zona', () => {
    expect(formatDate('2026-12-25', 'Asia/Jayapura')).toBe('25 Des 2026')
  })

  it('bulan dan tahun', () => {
    expect(formatMonthYear('2026-12-01')).toBe('Desember 2026')
  })

  it('jam 24-jam dengan titik dua per zona', () => {
    expect(formatTime(instant)).toBe('08:05')
    expect(formatTime('2026-12-04T13:30:00Z')).toBe('20:30')
    expect(formatTimeWithZone(instant, 'Asia/Jakarta')).toBe('08:05 WIB')
    expect(formatTimeWithZone(instant, 'Asia/Makassar')).toBe('09:05 WITA')
    expect(formatTimeWithZone(instant, 'Asia/Jayapura')).toBe('10:05 WIT')
    expect(formatDateTime(instant, 'Asia/Pontianak')).toBe('4 Des 2026 08:05 WIB')
  })

  it('zona di luar Indonesia tampil sebagai offset', () => {
    expect(timeZoneAbbreviation('Asia/Singapore', new Date(instant))).toBe('GMT+8')
  })

  it('menolak tanggal tidak valid', () => {
    expect(() => formatDate('bukan tanggal')).toThrow(RangeError)
  })

  it('tanggal dengan nama hari', () => {
    expect(formatDateWithWeekday('2026-12-25')).toBe('Jum, 25 Des 2026')
    expect(formatDateWithWeekday('2027-01-03')).toBe('Min, 3 Jan 2027')
    expect(formatLongDate('2026-08-17')).toBe('Senin, 17 Agustus 2026')
  })
})

describe('formatNumber', () => {
  it('memisahkan ribuan dengan titik', () => {
    expect(formatNumber(1240)).toBe('1.240')
    expect(formatNumber(-1_000_000n)).toBe('-1.000.000')
    expect(() => formatNumber(1.5)).toThrow(RangeError)
  })
})
