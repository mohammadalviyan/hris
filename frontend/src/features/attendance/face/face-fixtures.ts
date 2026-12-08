import type { ConsentText, FaceEnrollmentResult, FaceEnrollmentStatus, FacePose } from './face-api'

export const consentText: ConsentText = {
  kind: 'biometric',
  version: 'biometric-v1',
  title: 'Persetujuan pemrosesan data biometrik',
  effective_from: '2026-12-01',
  sections: [
    { heading: 'Tujuan', paragraphs: ['Data wajah dipakai hanya untuk verifikasi clock-in.'] },
    {
      heading: 'Lokasi penyimpanan',
      paragraphs: ['Template wajah terenkripsi dan disimpan di server di Indonesia.'],
    },
    { heading: 'Cara mencabut', paragraphs: ['Cabut persetujuan kapan saja dari halaman ini.'] },
  ],
  agreement: 'Saya menyetujui pemrosesan data wajah saya untuk verifikasi kehadiran.',
}

export const consent = {
  id: '0193a5d2-0000-7000-8000-00000000c001',
  kind: 'biometric' as const,
  text_version: 'biometric-v1',
  granted_at: '2026-12-08T02:15:00Z',
  revoked_at: null,
}

export const notStarted: FaceEnrollmentStatus = {
  consent: null,
  current_text_version: 'biometric-v1',
  enrolled: false,
  enrolled_at: null,
  quality_score: null,
  attempts_remaining: 10,
  attempts_reset_at: null,
}

export const consented: FaceEnrollmentStatus = { ...notStarted, consent }

export const enrolled: FaceEnrollmentStatus = {
  ...consented,
  enrolled: true,
  enrolled_at: '2026-12-08T02:20:00Z',
  quality_score: 84,
  attempts_remaining: 9,
}

export function pose(
  code: FacePose['pose'],
  issues: FacePose['issues'] = [],
  quality: number | null = issues.length > 0 ? 40 : 85,
): FacePose {
  return { pose: code, quality, accepted: issues.length === 0, issues }
}

export const enrollResult: FaceEnrollmentResult = {
  status: enrolled,
  poses: [pose('front'), pose('left'), pose('right')],
  replaced: false,
}
