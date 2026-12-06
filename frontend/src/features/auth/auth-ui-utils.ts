/** Nilai `aria-describedby` dari id keterangan dan error yang ada. */
export function describedBy(...ids: (string | false | undefined)[]): string | undefined {
  const value = ids.filter(Boolean).join(' ')
  return value === '' ? undefined : value
}

export const linkClass =
  'text-sm font-semibold text-brand-600 underline underline-offset-2 hover:text-brand-700'
