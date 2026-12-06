import { cn } from './utils'

describe('cn', () => {
  it.each([
    ['text-title-2 text-ink', 'text-title-2 text-ink'],
    ['text-body text-ink-muted', 'text-body text-ink-muted'],
    ['text-label text-caption', 'text-caption'],
    ['text-ink text-brand-700', 'text-brand-700'],
    ['h-control-md h-control-sm', 'h-control-sm'],
    ['w-sidebar w-sidebar-collapsed', 'w-sidebar-collapsed'],
    ['shadow-dialog shadow-panel', 'shadow-panel'],
    ['shadow-panel ring-brand-600', 'shadow-panel ring-brand-600'],
  ])('%s → %s', (input, expected) => {
    expect(cn(input)).toBe(expected)
  })
})
