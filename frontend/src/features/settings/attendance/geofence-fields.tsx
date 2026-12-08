/**
 * Titik dan radius geofence cabang: peta (dimuat malas) dan field latitude, longitude, radius yang
 * selalu sinkron. Field adalah jalur utama: bisa diisi dengan keyboard dan tetap berfungsi bila
 * peta atau ubinnya gagal dimuat. Klik/seret di peta mengisi field; field yang sah menggeser peta.
 */
import { MapPinOff } from 'lucide-react'
import { Component, type ReactNode, lazy, Suspense, useId, useState } from 'react'
import { useFormContext, useWatch } from 'react-hook-form'

import { TextField } from '@/components/form/form'
import { LoadingRegion, Skeleton } from '@/components/skeleton'
import { Button } from '@/components/ui/button'
import { formatCoordinates, formatMeters } from '@/features/org/org-format'

import {
  type BranchAttendanceInput,
  coordinateInput,
  parseCoordinate,
  parseRadius,
  RADIUS_DEFAULT,
} from './attendance-schemas'
import type { LatLng } from './geofence-map-canvas'

const GeofenceMapCanvas = lazy(() => import('./geofence-map-canvas'))

type Values = BranchAttendanceInput

/** Kegagalan memuat chunk peta tidak menjatuhkan form: field tetap bisa diisi. */
class MapBoundary extends Component<
  { readonly fallback: ReactNode; readonly children: ReactNode },
  { readonly failed: boolean }
> {
  override state = { failed: false }

  static getDerivedStateFromError() {
    return { failed: true }
  }

  override render() {
    return this.state.failed ? this.props.fallback : this.props.children
  }
}

function MapUnavailable({ children }: { readonly children: ReactNode }) {
  return (
    <div
      role="status"
      className="flex items-start gap-2 rounded-md border border-status-kuning-line bg-status-kuning-bg px-3 py-2.5 text-table text-status-kuning-fg"
    >
      <MapPinOff aria-hidden="true" className="mt-px size-4 shrink-0" />
      <p>{children}</p>
    </div>
  )
}

export function GeofenceFields() {
  const { control, setValue } = useFormContext<Values>()
  const [latitude, longitude, radiusText] = useWatch<
    Values,
    ['latitude', 'longitude', 'geofence_radius_m']
  >({ control, name: ['latitude', 'longitude', 'geofence_radius_m'] })
  const [tilesFailed, setTilesFailed] = useState(false)
  const [announcement, setAnnouncement] = useState('')
  const helpId = useId()

  const lat = parseCoordinate(latitude, -90, 90)
  const lng = parseCoordinate(longitude, -180, 180)
  const point: LatLng | null = lat !== null && lng !== null ? { lat, lng } : null
  const radius = parseRadius(radiusText)

  const setPoint = (next: LatLng) => {
    const options = { shouldDirty: true, shouldValidate: true, shouldTouch: true } as const
    setValue('latitude', coordinateInput(next.lat), options)
    setValue('longitude', coordinateInput(next.lng), options)
    setAnnouncement(`Titik dipindah ke ${formatCoordinates(next.lat, next.lng)}`)
  }

  const fallbackNote = 'Isi latitude dan longitude di bawah; titik bisa disalin dari aplikasi peta.'

  return (
    <fieldset className="flex min-w-0 flex-col gap-4">
      <legend className="mb-1 text-body font-semibold text-ink">Lokasi geofence</legend>
      <p id={helpId} className="-mt-2 text-table text-ink-muted">
        Klik peta atau seret penanda untuk memindahkan titik cabang. Lingkaran menunjukkan radius
        clock-in
        {point && radius !== null ? ` (${formatMeters(radius)})` : ''}.
      </p>
      <MapBoundary
        fallback={<MapUnavailable>Peta tidak dapat dimuat. {fallbackNote}</MapUnavailable>}
      >
        <Suspense
          fallback={
            <LoadingRegion label="Memuat peta">
              <Skeleton className="h-64 w-full" />
            </LoadingRegion>
          }
        >
          <GeofenceMapCanvas
            point={point}
            radius={radius}
            onPointChange={setPoint}
            onTileError={() => {
              setTilesFailed(true)
            }}
            label="Peta titik geofence cabang"
            describedBy={helpId}
          />
        </Suspense>
      </MapBoundary>
      {tilesFailed ? (
        <MapUnavailable>Gambar peta tidak dapat dimuat. {fallbackNote}</MapUnavailable>
      ) : null}
      <p role="status" aria-live="polite" className="sr-only">
        {announcement}
      </p>
      <div className="grid min-w-0 gap-4 sm:grid-cols-2">
        <TextField<Values>
          name="latitude"
          label="Latitude"
          inputMode="decimal"
          autoComplete="off"
          hint="Contoh: -6,2088"
        />
        <TextField<Values>
          name="longitude"
          label="Longitude"
          inputMode="decimal"
          autoComplete="off"
          hint="Contoh: 106,8456"
        />
      </div>
      <TextField<Values>
        name="geofence_radius_m"
        label="Radius geofence (meter)"
        inputMode="numeric"
        autoComplete="off"
        required
        hint={`Jarak maksimal dari titik cabang untuk clock-in, 10 sampai 5.000 m. Bawaan ${RADIUS_DEFAULT} m.`}
      />
      {point ? (
        <div>
          <Button
            type="button"
            variant="ghost"
            size="sm"
            onClick={() => {
              const options = { shouldDirty: true, shouldValidate: true } as const
              setValue('latitude', '', options)
              setValue('longitude', '', options)
              setAnnouncement('Titik cabang dihapus')
            }}
          >
            Hapus titik
          </Button>
        </div>
      ) : null}
    </fieldset>
  )
}
