import { ApiError } from '@/api/client'
import { describeError } from '@/lib/errors'

import type { FaceIssueCode, FacePose } from './face-api'
import type { PoseResults } from './pose-recorder'
import { POSES } from './poses'

/** Pesan per kode masalah pose dari server: apa yang salah dan cara memperbaikinya. */
export const FACE_ISSUE_MESSAGES: Record<FaceIssueCode, string> = {
  too_large: 'Ukuran foto terlalu besar. Ambil ulang foto.',
  invalid_format: 'Foto tidak dapat dibaca. Ambil ulang foto.',
  too_small: 'Resolusi foto terlalu kecil. Ambil ulang, atau gunakan kamera lain.',
  too_dark: 'Terlalu gelap. Pindah ke tempat lebih terang atau hadapkan wajah ke sumber cahaya.',
  too_bright: 'Terlalu terang. Hindari cahaya langsung ke kamera, mis. jendela di belakang Anda.',
  blurry: 'Foto buram. Pegang ponsel tetap diam dan bersihkan lensa kamera.',
  no_face: 'Wajah tidak terdeteksi. Posisikan seluruh wajah di dalam bingkai oval.',
  multiple_faces: 'Terdeteksi lebih dari satu wajah. Pastikan hanya Anda yang terlihat.',
  face_too_small: 'Wajah terlalu jauh. Dekatkan wajah hingga mengisi bingkai oval.',
  face_not_centered: 'Wajah tidak di tengah. Posisikan wajah di tengah bingkai oval.',
  wrong_pose: 'Arah wajah tidak sesuai pose. Ikuti petunjuk arah, cukup menoleh sedikit.',
  different_person: 'Wajah berbeda dengan foto lain. Ketiga foto harus wajah Anda sendiri.',
}

const GENERIC_ISSUE = 'Foto belum memenuhi syarat. Ambil ulang foto.'

export function issueMessage(code: string): string {
  return code in FACE_ISSUE_MESSAGES ? FACE_ISSUE_MESSAGES[code as FaceIssueCode] : GENERIC_ISSUE
}

/** Hasil server per pose untuk `PoseRecorder`; beberapa masalah digabung jadi satu kalimat. */
export function toPoseResults(poses: readonly FacePose[]): PoseResults {
  const results: PoseResults = {}
  for (const pose of poses) {
    results[pose.pose] = pose.accepted
      ? { accepted: true }
      : {
          accepted: false,
          message: pose.issues.length > 0 ? pose.issues.map(issueMessage).join(' ') : GENERIC_ISSUE,
        }
  }
  return results
}

/**
 * Hasil per pose dari 422 tanpa `poses` (mis. part foto kurang): `errors[]` memakai
 * `field` = nama pose dan `code` = kode masalah.
 */
export function poseResultsFromFieldErrors(error: unknown): PoseResults | null {
  if (!(error instanceof ApiError) || error.status !== 422) return null
  const results: PoseResults = {}
  for (const fieldError of error.fieldErrors) {
    const pose = POSES.find((item) => item.id === fieldError.field)
    if (!pose) continue
    const previous = results[pose.id]?.message
    const message = issueMessage(fieldError.code)
    results[pose.id] = {
      accepted: false,
      message: previous ? `${previous} ${message}` : message,
    }
  }
  return Object.keys(results).length > 0 ? results : null
}

/** Pesan untuk unggah yang gagal tanpa penilaian per pose. */
export function uploadErrorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.status === 413) {
      return 'Ukuran foto terlalu besar untuk dikirim. Ambil ulang foto, lalu kirim lagi.'
    }
    if (error.status === 429) {
      return 'Terlalu banyak percobaan pendaftaran. Tunggu sebentar, lalu coba lagi.'
    }
    if (error.status === 409) {
      return 'Persetujuan data wajah Anda tidak aktif lagi. Setujui kembali untuk melanjutkan.'
    }
  }
  return describeError(error).message
}
