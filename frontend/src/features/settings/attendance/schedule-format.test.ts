import {
  formatScheduleSummary,
  formatTolerance,
  formatWorkdays,
  parseTime,
} from './schedule-format'

describe('formatWorkdays', () => {
  it('meringkas hari berurutan jadi rentang', () => {
    expect(formatWorkdays([1, 2, 3, 4, 5])).toBe('Sen–Jum')
    expect(formatWorkdays([5, 1, 3])).toBe('Sen, Rab, Jum')
    expect(formatWorkdays([1, 2, 4, 5, 6])).toBe('Sen, Sel, Kam–Sab')
    expect(formatWorkdays([1, 2, 3, 4, 5, 6, 7])).toBe('Setiap hari')
    expect(formatWorkdays([])).toBe('Tanpa hari kerja')
  })
})

describe('parseTime', () => {
  it.each([
    ['8', '08:00'],
    ['08', '08:00'],
    ['8:30', '08:30'],
    ['08.30', '08:30'],
    ['0830', '08:30'],
    ['830', '08:30'],
    ['17 00', '17:00'],
    ['23:59', '23:59'],
  ])('menerima %s sebagai %s', (input, expected) => {
    expect(parseTime(input)).toBe(expected)
  })

  it.each(['24:00', '8:60', 'jam 8', '', '12345'])('menolak %s', (input) => {
    expect(parseTime(input)).toBeNull()
  })
})

describe('ringkasan jadwal', () => {
  it('menyebut hari, jam, dan istirahat', () => {
    expect(
      formatScheduleSummary({
        days_of_week: [1, 2, 3, 4, 5],
        start_time: '08:00',
        end_time: '17:00',
        break_minutes: 60,
      }),
    ).toBe('Sen–Jum, 08:00–17:00, istirahat 60 menit')
    expect(
      formatScheduleSummary({
        days_of_week: [6],
        start_time: '09:00',
        end_time: '12:00',
        break_minutes: 0,
      }),
    ).toBe('Sab, 09:00–12:00, tanpa istirahat')
    expect(formatTolerance(0)).toBe('Tanpa toleransi')
    expect(formatTolerance(15)).toBe('15 menit')
  })
})
