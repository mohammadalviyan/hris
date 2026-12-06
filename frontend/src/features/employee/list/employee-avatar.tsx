function initials(name: string): string {
  return name
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((part) => part[0]?.toUpperCase() ?? '')
    .join('')
}

export function EmployeeAvatar({
  name,
  photoUrl,
}: {
  readonly name: string
  readonly photoUrl: string | null
}) {
  // Foto dan inisial hanya hiasan: nama tertulis di sebelahnya.
  return photoUrl ? (
    <img
      src={photoUrl}
      alt=""
      loading="lazy"
      className="size-9 shrink-0 rounded-full bg-surface-page object-cover"
    />
  ) : (
    <span
      aria-hidden="true"
      className="flex size-9 shrink-0 items-center justify-center rounded-full bg-brand-50 text-caption font-semibold text-brand-600"
    >
      {initials(name)}
    </span>
  )
}
