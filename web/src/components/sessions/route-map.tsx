import { Locate, LocateFixed } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import mapboxgl from 'mapbox-gl'
import 'mapbox-gl/dist/mapbox-gl.css'
import { type Playback } from '@/lib/playback'
import { useIsDark } from '@/lib/theme'

export type RoutePoint = { i: number; t: number; lng: number; lat: number; speed: number; inSession: boolean }
export type RoutePosition = { lng: number; lat: number; bearing: number | null }

type RouteMapProps = {
  points: RoutePoint[]
  maxSpeed: number
  playback: Playback
  locate: (ms: number) => RoutePosition | null
}

const token = import.meta.env.VITE_MAPBOX_ACCESS_TOKEN as string | undefined
const seqSteps = ['--seq-1', '--seq-2', '--seq-3', '--seq-4', '--seq-5', '--seq-6', '--seq-7']

function cssVar(name: string) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim()
}

function speedBand(speed: number, maxSpeed: number) {
  return Math.min(seqSteps.length - 1, Math.max(0, Math.floor((speed / Math.max(maxSpeed, 1)) * seqSteps.length)))
}

// routeData joins consecutive points into one line per run of the same speed
// band, since many two-point segments are dropped when the source is tiled.
function routeData(points: RoutePoint[], maxSpeed: number): GeoJSON.FeatureCollection<GeoJSON.LineString> {
  const features: GeoJSON.Feature<GeoJSON.LineString>[] = []
  let line: GeoJSON.Position[] = []
  let key = ''
  const flush = (props: { band: number; inSession: boolean }) => {
    if (line.length > 1)
      features.push({ type: 'Feature', properties: props, geometry: { type: 'LineString', coordinates: line } })
  }
  let props = { band: 0, inSession: false }
  for (let k = 0; k < points.length; k++) {
    const p = points[k]
    const prev = points[k - 1]
    const next = { band: speedBand(p.speed, maxSpeed), inSession: p.inSession }
    const nextKey = `${next.band}:${next.inSession}`
    if (!prev || p.i - prev.i > 1) {
      flush(props)
      line = [[p.lng, p.lat]]
    } else if (nextKey !== key) {
      line.push([p.lng, p.lat])
      flush(props)
      line = [
        [prev.lng, prev.lat],
        [p.lng, p.lat],
      ]
    } else {
      line.push([p.lng, p.lat])
    }
    key = nextKey
    props = next
  }
  flush(props)
  return { type: 'FeatureCollection', features }
}

function nearest(points: RoutePoint[], lng: number, lat: number) {
  const scale = Math.cos((lat * Math.PI) / 180)
  let best: RoutePoint | null = null
  let bestDistance = Infinity
  for (const p of points) {
    const d = ((p.lng - lng) * scale) ** 2 + (p.lat - lat) ** 2
    if (d < bestDistance) {
      bestDistance = d
      best = p
    }
  }
  return best
}

type LngLat = { lng: number; lat: number }

function pointData(points: (LngLat | null | undefined)[]): GeoJSON.FeatureCollection<GeoJSON.Point> {
  return {
    type: 'FeatureCollection',
    features: points
      .filter((p): p is LngLat => !!p)
      .map((p, k) => ({
        type: 'Feature',
        properties: { k },
        geometry: { type: 'Point', coordinates: [p.lng, p.lat] },
      })),
  }
}

function bandColor(): mapboxgl.ExpressionSpecification {
  return ['to-color', ['at', ['get', 'band'], ['literal', seqSteps.map(cssVar)]]] as mapboxgl.ExpressionSpecification
}

function markerElement() {
  const element = document.createElement('div')
  element.className = 'pointer-events-none relative size-5'
  element.innerHTML =
    '<div data-arrow class="absolute -top-2 left-1/2 hidden -translate-x-1/2 border-x-[5px] border-b-[8px] border-x-transparent border-b-hud"></div>' +
    '<div class="size-5 rounded-full border-[3px] border-panel bg-hud shadow-md"></div>'
  return element
}

export function RouteMap({ points, maxSpeed, playback, locate }: RouteMapProps) {
  const containerRef = useRef<HTMLDivElement>(null)
  const mapRef = useRef<mapboxgl.Map | null>(null)
  const [ready, setReady] = useState(false)
  const pointsRef = useRef(points)
  const locateRef = useRef(locate)
  const dark = useIsDark()
  const darkRef = useRef(dark)
  const [controls, setControls] = useState<HTMLElement | null>(null)
  const [follow, setFollow] = useState(false)
  const followRef = useRef(follow)
  const recenterRef = useRef<(() => void) | null>(null)

  useEffect(() => {
    followRef.current = follow
  }, [follow])

  useEffect(() => {
    pointsRef.current = points
    locateRef.current = locate
  }, [points, locate])

  useEffect(() => {
    if (!containerRef.current || !token) return
    const map = new mapboxgl.Map({
      container: containerRef.current,
      accessToken: token,
      style: 'mapbox://styles/mapbox/standard',
      config: {
        basemap: {
          theme: 'monochrome',
          lightPreset: darkRef.current ? 'night' : 'day',
          show3dObjects: false,
          showPointOfInterestLabels: false,
          showTransitLabels: false,
        },
      },
      attributionControl: false,
      projection: 'mercator',
    })
    map.addControl(new mapboxgl.AttributionControl({ compact: true }), 'bottom-right')
    map.addControl(new mapboxgl.NavigationControl({ showCompass: false }), 'top-right')
    const followControl = document.createElement('div')
    followControl.className = 'mapboxgl-ctrl mapboxgl-ctrl-group'
    map.addControl({ onAdd: () => followControl, onRemove: () => followControl.remove() }, 'top-right')
    map.on('dragstart', () => setFollow(false))
    mapRef.current = map
    const resizer = new ResizeObserver(() => map.resize())
    resizer.observe(containerRef.current)

    map.on('style.load', () => {
      const empty: GeoJSON.FeatureCollection = { type: 'FeatureCollection', features: [] }
      map.addSource('route', { type: 'geojson', data: empty, tolerance: 0.1 })
      map.addSource('ends', { type: 'geojson', data: empty })
      map.addSource('hover', { type: 'geojson', data: empty })
      map.addLayer({
        id: 'route-context',
        type: 'line',
        slot: 'top',
        source: 'route',
        filter: ['!', ['get', 'inSession']],
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-width': 2, 'line-dasharray': [1.5, 1.5], 'line-emissive-strength': 1 },
      })
      map.addLayer({
        id: 'route-session',
        type: 'line',
        slot: 'top',
        source: 'route',
        filter: ['get', 'inSession'],
        layout: { 'line-cap': 'round', 'line-join': 'round' },
        paint: { 'line-width': 4, 'line-emissive-strength': 1 },
      })
      map.addLayer({
        id: 'route-hit',
        type: 'line',
        slot: 'top',
        source: 'route',
        paint: { 'line-width': 16, 'line-opacity': 0 },
      })
      map.addLayer({
        id: 'ends',
        type: 'circle',
        slot: 'top',
        source: 'ends',
        paint: { 'circle-radius': 5, 'circle-stroke-width': 2, 'circle-emissive-strength': 1 },
      })
      map.addLayer({
        id: 'hover',
        type: 'circle',
        slot: 'top',
        source: 'hover',
        paint: {
          'circle-radius': 6,
          'circle-stroke-width': 2,
          'circle-opacity': 0.7,
          'circle-emissive-strength': 1,
        },
      })
      setControls(followControl)
      setReady(true)
    })

    map.on('mousemove', 'route-hit', (e) => {
      const p = nearest(pointsRef.current, e.lngLat.lng, e.lngLat.lat)
      if (p) playback.setHover(p.t)
    })
    map.on('click', 'route-hit', (e) => {
      const p = nearest(pointsRef.current, e.lngLat.lng, e.lngLat.lat)
      if (p) playback.seek(p.t)
    })
    map.on('mouseenter', 'route-hit', () => (map.getCanvas().style.cursor = 'pointer'))
    map.on('mouseleave', 'route-hit', () => {
      map.getCanvas().style.cursor = ''
      playback.setHover(null)
    })
    map.on('mouseout', () => playback.setHover(null))

    return () => {
      resizer.disconnect()
      setReady(false)
      mapRef.current = null
      map.remove()
    }
  }, [playback])

  useEffect(() => {
    const map = mapRef.current
    if (!map || !ready) return
    ;(map.getSource('route') as mapboxgl.GeoJSONSource).setData(routeData(points, maxSpeed))
    const session = points.filter((p) => p.inSession)
    ;(map.getSource('ends') as mapboxgl.GeoJSONSource).setData(pointData([session[0], session.at(-1)]))
    const fit = session.length > 1 ? session : points
    if (fit.length > 0) {
      const bounds = new mapboxgl.LngLatBounds()
      for (const p of fit) bounds.extend([p.lng, p.lat])
      map.fitBounds(bounds, { padding: 48, maxZoom: 16, duration: 0 })
    }
  }, [ready, points, maxSpeed])

  useEffect(() => {
    const map = mapRef.current
    if (!map || !ready) return
    map.setConfigProperty('basemap', 'lightPreset', dark ? 'night' : 'day')
    map.setPaintProperty('route-context', 'line-color', cssVar('--muted-foreground'))
    map.setPaintProperty('route-session', 'line-color', bandColor())
    map.setPaintProperty('ends', 'circle-color', ['match', ['get', 'k'], 0, cssVar('--foreground'), cssVar('--panel')])
    map.setPaintProperty('ends', 'circle-stroke-color', cssVar('--foreground'))
    map.setPaintProperty('hover', 'circle-color', cssVar('--hud'))
    map.setPaintProperty('hover', 'circle-stroke-color', cssVar('--panel'))
  }, [ready, dark])

  useEffect(() => {
    const map = mapRef.current
    if (!map || !ready) return
    const element = markerElement()
    const arrow = element.querySelector<HTMLElement>('[data-arrow]')!
    const marker = new mapboxgl.Marker({ element, rotationAlignment: 'map', pitchAlignment: 'map' })
    let placed = false
    let hover: number | null | undefined
    let easing = false
    const settle = () => (easing = false)
    map.on('moveend', settle)
    recenterRef.current = () => {
      const position = locateRef.current(playback.time)
      if (!position) return
      easing = true
      map.easeTo({ center: [position.lng, position.lat], zoom: Math.max(map.getZoom(), 15), duration: 700 })
    }

    const update = () => {
      const position = locateRef.current(playback.time)
      if (position) {
        marker.setLngLat([position.lng, position.lat])
        if (!placed) {
          marker.addTo(map)
          placed = true
        }
        arrow.classList.toggle('hidden', position.bearing === null)
        marker.setRotation(position.bearing ?? 0)
        if (followRef.current) {
          if (!easing) map.setCenter([position.lng, position.lat])
        } else if (playback.playing && !easing && !map.getBounds()?.contains([position.lng, position.lat])) {
          easing = true
          map.easeTo({ center: [position.lng, position.lat], duration: 600 })
        }
      }
      if (playback.hover !== hover) {
        hover = playback.hover
        const at = hover === null ? null : locateRef.current(hover)
        ;(map.getSource('hover') as mapboxgl.GeoJSONSource).setData(pointData([at]))
      }
    }
    update()
    const unsubscribe = playback.subscribe(update)
    return () => {
      unsubscribe()
      map.off('moveend', settle)
      recenterRef.current = null
      marker.remove()
    }
  }, [ready, playback])

  if (!token) {
    return (
      <div className="flex h-full items-center justify-center p-6 text-center text-sm text-muted-foreground">
        Maps aren’t set up for this deployment.
      </div>
    )
  }
  return (
    <>
      <div ref={containerRef} className="h-full w-full" />
      {controls &&
        createPortal(
          <button
            type="button"
            aria-label={follow ? 'Stop following the playhead' : 'Follow the playhead'}
            aria-pressed={follow}
            title={follow ? 'Stop following' : 'Follow'}
            className="flex! items-center justify-center"
            onClick={() => {
              if (follow) return setFollow(false)
              setFollow(true)
              recenterRef.current?.()
            }}
          >
            {follow ? <LocateFixed className="size-4.5 text-hud" /> : <Locate className="size-4.5 text-black/75" />}
          </button>,
          controls,
        )}
    </>
  )
}
