import type { CameraErrorKind } from './camera'

export interface CameraProblem {
  readonly title: string
  /** Langkah pemulihan, urut. */
  readonly steps: readonly string[]
  /** Apakah "Coba lagi" masuk akal tanpa pindah perangkat atau alamat. */
  readonly retry: boolean
}

/** Teks pemulihan per jenis gangguan kamera (T04, nanti juga T01). */
export const CAMERA_PROBLEMS: Record<CameraErrorKind, CameraProblem> = {
  denied: {
    title: 'Izin kamera ditolak',
    steps: [
      'Ketuk ikon gembok atau pengaturan situs di samping alamat halaman.',
      'Pilih Kamera, lalu ubah menjadi Izinkan.',
      'Kembali ke sini dan ketuk Coba lagi. Bila masih ditolak, muat ulang halaman.',
    ],
    retry: true,
  },
  'not-found': {
    title: 'Kamera tidak ditemukan',
    steps: [
      'Pastikan perangkat punya kamera depan dan kamera tidak dinonaktifkan di pengaturan perangkat.',
      'Bila memakai webcam, sambungkan lalu ketuk Coba lagi.',
    ],
    retry: true,
  },
  'in-use': {
    title: 'Kamera sedang dipakai aplikasi lain',
    steps: [
      'Tutup aplikasi lain yang memakai kamera, mis. video call atau aplikasi kamera.',
      'Ketuk Coba lagi.',
    ],
    retry: true,
  },
  interrupted: {
    title: 'Kamera berhenti',
    steps: [
      'Kamera dimatikan oleh perangkat, mis. karena aplikasi lain memakainya atau layar terkunci.',
      'Ketuk Coba lagi untuk menyalakannya. Foto yang sudah diambil tetap tersimpan di halaman ini.',
    ],
    retry: true,
  },
  insecure: {
    title: 'Kamera hanya bisa dipakai di alamat aman',
    steps: [
      'Buka aplikasi lewat alamat perusahaan Anda yang diawali https://.',
      'Bila alamatnya sudah https:// dan pesan ini tetap muncul, hubungi HR.',
    ],
    retry: false,
  },
  unsupported: {
    title: 'Browser ini tidak mendukung kamera',
    steps: ['Buka halaman ini di Chrome, Safari, atau Firefox versi terbaru.'],
    retry: false,
  },
  unknown: {
    title: 'Kamera belum dapat dinyalakan',
    steps: ['Ketuk Coba lagi. Bila masih gagal, muat ulang halaman atau gunakan browser lain.'],
    retry: true,
  },
}
