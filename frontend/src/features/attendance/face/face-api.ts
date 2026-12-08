/**
 * Adapter API T04 (HRIS-015): teks persetujuan biometrik, persetujuan, cabut, unggah 3 pose, dan
 * status pendaftaran. Semua untuk karyawan pemanggil sendiri (`me.clock_in`, Self). Foto dikirim
 * hanya ke API kita sebagai multipart dan tidak disimpan di klien.
 */
import { queryOptions } from '@tanstack/react-query'

import { ApiError, api, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'

import type { PoseId } from './poses'

type Schemas = components['schemas']

export type ConsentText = Schemas['ConsentText']
export type Consent = Schemas['Consent']
export type FaceEnrollmentStatus = Schemas['FaceEnrollmentStatus']
export type FaceEnrollmentResult = Schemas['FaceEnrollmentResult']
export type FacePose = Schemas['FacePose']
export type FaceIssueCode = Schemas['FaceIssueCode']

export const faceKeys = {
  all: ['face-enrollment'] as const,
  status: ['face-enrollment', 'status'] as const,
  consentText: ['face-enrollment', 'consent-text'] as const,
}

export const faceStatusQuery = queryOptions({
  queryKey: faceKeys.status,
  queryFn: ({ signal }) => unwrap(api.GET('/api/v1/me/face-enrollments/status', { signal })),
})

export const consentTextQuery = queryOptions({
  queryKey: faceKeys.consentText,
  queryFn: ({ signal }) => unwrap(api.GET('/api/v1/consent-texts/biometric', { signal })),
})

export function grantConsent(textVersion: string): Promise<Consent> {
  return unwrap(
    api.POST('/api/v1/me/consents', {
      body: { kind: 'biometric', text_version: textVersion, accepted: true },
    }),
  )
}

export function revokeConsent(): Promise<Consent> {
  return unwrap(api.POST('/api/v1/me/consents/biometric/revoke'))
}

/** Ketiga pose dalam satu request multipart (part `front`, `left`, `right`). */
export function uploadPoses(photos: Readonly<Record<PoseId, Blob>>): Promise<FaceEnrollmentResult> {
  const form = new FormData()
  for (const pose of ['front', 'left', 'right'] as const) {
    form.append(pose, photos[pose], `${pose}.jpg`)
  }
  return unwrap(
    api.POST('/api/v1/me/face-enrollments', {
      // Tipe body dari kontrak adalah string biner; isinya FormData yang dikirim apa adanya.
      body: { front: '', left: '', right: '' },
      bodySerializer: () => form,
    }),
  )
}

function isFacePose(value: unknown): value is FacePose {
  return (
    typeof value === 'object' &&
    value !== null &&
    'pose' in value &&
    'accepted' in value &&
    'issues' in value &&
    Array.isArray(value.issues)
  )
}

/** Penilaian per pose dari problem 422 pendaftaran wajah, bila ada. */
export function rejectedPoses(error: unknown): readonly FacePose[] | null {
  if (!(error instanceof ApiError) || error.status !== 422) return null
  const poses: unknown = (error.problem as { poses?: unknown } | undefined)?.poses
  if (!Array.isArray(poses)) return null
  return poses.filter(isFacePose)
}
