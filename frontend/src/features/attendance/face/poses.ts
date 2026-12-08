/** Tiga pose pendaftaran wajah T04, dalam urutan rekam. */
export const POSES = [
  {
    id: 'front',
    label: 'Depan',
    instruction: 'Lihat lurus ke kamera',
    hint: 'Wajah di tengah bingkai, mata sejajar garis bantu.',
  },
  {
    id: 'left',
    label: 'Sedikit kiri',
    instruction: 'Tolehkan wajah sedikit ke kiri Anda',
    hint: 'Cukup sedikit, kedua mata tetap terlihat.',
  },
  {
    id: 'right',
    label: 'Sedikit kanan',
    instruction: 'Tolehkan wajah sedikit ke kanan Anda',
    hint: 'Cukup sedikit, kedua mata tetap terlihat.',
  },
] as const

export type PoseId = (typeof POSES)[number]['id']

export const POSE_COUNT = POSES.length

/** "Pose 2 dari 3: tolehkan wajah sedikit ke kiri Anda" untuk live region. */
export function poseAnnouncement(index: number): string {
  const pose = POSES[index]
  if (!pose) return ''
  const instruction = pose.instruction.charAt(0).toLowerCase() + pose.instruction.slice(1)
  return `Pose ${String(index + 1)} dari ${String(POSE_COUNT)}: ${instruction}`
}
