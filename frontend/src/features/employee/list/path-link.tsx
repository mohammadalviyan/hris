import { useRouter } from '@tanstack/react-router'
import type { ComponentProps, MouseEvent } from 'react'

/**
 * Tautan ke path yang route-nya dibuat modul lain (detail K02 di HRIS-010, form K03 di HRIS-011,
 * impor K04 di HRIS-012), jadi belum dikenal tipe router di cabang ini. Tetap `<a href>` biasa
 * (buka di tab baru, salin tautan), tetapi klik biasa berpindah halaman di dalam SPA.
 */
export function PathLink({
  href,
  onClick,
  ...props
}: ComponentProps<'a'> & { readonly href: `/${string}` }) {
  const router = useRouter()
  const handleClick = (event: MouseEvent<HTMLAnchorElement>) => {
    onClick?.(event)
    if (
      event.defaultPrevented ||
      event.button !== 0 ||
      event.metaKey ||
      event.ctrlKey ||
      event.shiftKey ||
      event.altKey
    ) {
      return
    }
    event.preventDefault()
    void router.navigate({ href })
  }
  return <a href={href} onClick={handleClick} {...props} />
}
