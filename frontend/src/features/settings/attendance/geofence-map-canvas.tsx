/**
 * Peta Leaflet untuk titik dan radius geofence cabang. Modul ini (beserta Leaflet dan CSS-nya)
 * hanya dimuat lewat `React.lazy` saat panel kehadiran cabang dibuka, jadi tidak masuk chunk
 * halaman lain. Peta hanya pelengkap: field latitude, longitude, dan radius di form tetap jalur
 * utama untuk keyboard, pembaca layar, dan saat ubin peta gagal dimuat.
 */
import 'leaflet/dist/leaflet.css'

import L from 'leaflet'
import { useEffect, useRef } from 'react'

import {
  INDONESIA_CENTER,
  INDONESIA_ZOOM,
  MAP_ATTRIBUTION,
  MAP_TILE_URL,
  POINT_ZOOM,
} from './map-config'

export interface LatLng {
  readonly lat: number
  readonly lng: number
}

export interface GeofenceMapCanvasProps {
  /** Titik cabang yang sah, atau `null` bila belum ada/field belum sah. */
  readonly point: LatLng | null
  /** Radius yang sah dalam meter, atau `null`. */
  readonly radius: number | null
  /** Klik peta atau seret penanda. */
  readonly onPointChange: (point: LatLng) => void
  /** Ubin pertama gagal dimuat (jaringan, server ubin, atau diblokir). */
  readonly onTileError: () => void
  readonly label: string
  readonly describedBy?: string
}

// Warna token brand-600 (docs/design/tokens.json); Leaflet butuh nilai warna, bukan kelas.
const BRAND = '#0b6e69'

// Penanda tanpa gambar (gambar bawaan Leaflet tidak ikut bundler).
const pinIcon = L.divIcon({
  className: '',
  html: `<span style="display:block;width:18px;height:18px;border-radius:9999px;background:${BRAND};border:3px solid #fff;box-shadow:0 1px 4px rgba(0,0,0,.45)"></span>`,
  iconSize: [18, 18],
  iconAnchor: [9, 9],
})

export default function GeofenceMapCanvas({
  point,
  radius,
  onPointChange,
  onTileError,
  label,
  describedBy,
}: GeofenceMapCanvasProps) {
  const containerRef = useRef<HTMLDivElement>(null)
  const mapRef = useRef<L.Map | null>(null)
  const markerRef = useRef<L.Marker | null>(null)
  const circleRef = useRef<L.Circle | null>(null)
  // Callback terbaru tanpa membuat ulang peta.
  const handlers = useRef({ onPointChange, onTileError })
  useEffect(() => {
    handlers.current = { onPointChange, onTileError }
  })

  // Buat peta sekali.
  useEffect(() => {
    const container = containerRef.current
    if (!container) return
    const map = L.map(container, {
      center: point ? [point.lat, point.lng] : [INDONESIA_CENTER.lat, INDONESIA_CENTER.lng],
      zoom: point ? POINT_ZOOM : INDONESIA_ZOOM,
      // Gulir halaman/panel tidak tertahan peta; zoom lewat tombol, dua jari, atau Shift+gulir.
      scrollWheelZoom: 'center',
    })
    let tileFailed = false
    L.tileLayer(MAP_TILE_URL, { attribution: MAP_ATTRIBUTION, maxZoom: 19 })
      .on('tileerror', () => {
        if (tileFailed) return
        tileFailed = true
        handlers.current.onTileError()
      })
      .addTo(map)
    map.on('click', (event: L.LeafletMouseEvent) => {
      handlers.current.onPointChange({ lat: event.latlng.lat, lng: event.latlng.lng })
    })
    mapRef.current = map

    // Panel samping beranimasi saat dibuka: ukur ulang saat ukuran wadah berubah.
    const observer =
      typeof ResizeObserver === 'undefined'
        ? null
        : new ResizeObserver(() => {
            map.invalidateSize()
          })
    observer?.observe(container)

    return () => {
      observer?.disconnect()
      map.remove()
      mapRef.current = null
      markerRef.current = null
      circleRef.current = null
    }
    // Titik awal hanya dipakai saat peta dibuat; perubahan berikutnya ditangani efek di bawah.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Sinkronkan penanda dan lingkaran dengan field form.
  const lat = point?.lat
  const lng = point?.lng
  useEffect(() => {
    const map = mapRef.current
    if (!map) return
    if (lat === undefined || lng === undefined) {
      markerRef.current?.remove()
      circleRef.current?.remove()
      markerRef.current = null
      circleRef.current = null
      return
    }
    const latLng = L.latLng(lat, lng)
    if (markerRef.current) {
      markerRef.current.setLatLng(latLng)
    } else {
      const marker = L.marker(latLng, { icon: pinIcon, draggable: true, keyboard: false })
      marker.on('dragend', () => {
        const next = marker.getLatLng()
        handlers.current.onPointChange({ lat: next.lat, lng: next.lng })
      })
      marker.addTo(map)
      markerRef.current = marker
      // Titik pertama (mis. diketik): dekatkan peta ke sana.
      map.setView(latLng, Math.max(map.getZoom(), POINT_ZOOM))
    }
    if (!map.getBounds().contains(latLng)) map.panTo(latLng)
  }, [lat, lng])

  useEffect(() => {
    const map = mapRef.current
    if (!map) return
    if (lat === undefined || lng === undefined || radius === null) {
      circleRef.current?.remove()
      circleRef.current = null
      return
    }
    const latLng = L.latLng(lat, lng)
    if (circleRef.current) {
      circleRef.current.setLatLng(latLng).setRadius(radius)
    } else {
      circleRef.current = L.circle(latLng, {
        radius,
        color: BRAND,
        weight: 2,
        fillColor: BRAND,
        fillOpacity: 0.15,
        interactive: false,
      }).addTo(map)
    }
  }, [lat, lng, radius])

  return (
    <div
      ref={containerRef}
      role="region"
      aria-label={label}
      aria-describedby={describedBy}
      data-testid="geofence-map"
      className="relative z-0 h-64 w-full overflow-hidden rounded-md border border-line bg-surface-page"
    />
  )
}
