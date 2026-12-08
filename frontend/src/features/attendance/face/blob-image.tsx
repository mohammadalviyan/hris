import { type ComponentProps, useCallback } from 'react'

/**
 * `<img>` dari blob foto di memori. Object URL dibuat saat gambar dipasang dan dicabut saat blob
 * berganti atau gambar dilepas, agar foto wajah tidak tertinggal di memori browser.
 */
export function BlobImage({
  blob,
  alt,
  ...props
}: { readonly blob: Blob; readonly alt: string } & Omit<ComponentProps<'img'>, 'src' | 'ref'>) {
  const attach = useCallback(
    (image: HTMLImageElement | null) => {
      if (!image) return undefined
      const url = URL.createObjectURL(blob)
      image.src = url
      return () => {
        URL.revokeObjectURL(url)
        image.removeAttribute('src')
      }
    },
    [blob],
  )
  return <img ref={attach} alt={alt} {...props} />
}
