import { clsx, type ClassValue } from 'clsx'
import { extendTailwindMerge } from 'tailwind-merge'

/**
 * tailwind-merge yang mengenal token kustom di `index.css`. Tanpa ini, `text-title-2 text-ink`
 * dianggap dua warna teks sehingga ukuran teks hilang, dan `h-control-md h-control-sm` tidak
 * dianggap bertentangan. Tambahkan token baru di sini bila menambah `--text-*`, `--shadow-*`,
 * atau `--spacing-*` di tema.
 */
const twMerge = extendTailwindMerge({
  extend: {
    theme: {
      text: ['display', 'title-1', 'title-2', 'body', 'table', 'label', 'caption', 'number-xl'],
      shadow: ['card', 'panel', 'dialog'],
      spacing: [
        'control-sm',
        'control-md',
        'control-lg',
        'sidebar',
        'sidebar-collapsed',
        'header',
        'header-mobile',
        'panel',
        'dialog',
      ],
    },
  },
})

/** Gabungkan kelas Tailwind; kelas yang bertentangan diselesaikan oleh tailwind-merge. */
export function cn(...inputs: ClassValue[]): string {
  return twMerge(clsx(inputs))
}
