import { useEffect, useId, useRef, useState } from 'react'
import type { Feature, Geometry, MultiPolygon, Polygon } from 'geojson'
import wemapgl from 'wemap-gl-js'
import './MapSearchControl.css'

type MapInstance = InstanceType<typeof wemapgl.Map>
type Marker = InstanceType<typeof wemapgl.Marker>
type BBox = [number, number, number, number]
type Suggestion = { kind: 'area' | 'place'; label: string; subtitle?: string; area_id?: number; token?: string }
type Suggestions = { items: Suggestion[]; place_available: boolean }
type Resolved = { kind: 'area' | 'place'; label: string; geometry: Geometry; bbox?: BBox }

async function search<T>(endpoint: string, params: URLSearchParams, signal: AbortSignal): Promise<T> {
  // Match the other first-party API clients; also accept a configured API prefix.
  const base = (import.meta.env.VITE_API_URL?.trim() || window.location.origin).replace(/\/+$/, '').replace(/\/api\/v1$/, '')
  const response = await fetch(base + '/api/v1/map-search/' + endpoint + '?' + params.toString(), {
    signal, headers: { Accept: 'application/json' }, cache: 'no-store',
  })
  if (!response.ok) {
    let detail = ''
    if (endpoint === 'resolve' && (response.status === 422 || response.status === 503)) {
      const payload = await response.json().catch(() => null) as { error?: { message?: unknown } } | null
      const value = payload?.error?.message
      if (typeof value === 'string' && value.trim().length > 0 && value.length <= 240 &&
        !/[<>\x00-\x1f]/.test(value)) detail = value.trim()
    }
    throw new Error(detail || (response.status === 429 ? 'Quá nhiều lượt tìm. Hãy thử lại sau.'
      : response.status === 404 && endpoint === 'resolve' ? 'Kết quả không còn khả dụng. Hãy tìm lại.'
        : response.status === 422 && endpoint === 'resolve' ? 'Kết quả nằm ngoài phạm vi hoặc đã hết hạn. Hãy tìm lại.'
        : response.status === 503 ? 'Nguồn địa điểm tạm thời không khả dụng.'
        : 'Không tải được kết quả tìm kiếm. Hãy thử lại.'))
  }
  return (await response.json() as { data: T }).data
}

function position(value: unknown): value is [number, number] {
  return Array.isArray(value) && value.length >= 2 && Number.isFinite(value[0]) && Number.isFinite(value[1]) &&
    Math.abs(value[0]) <= 180 && Math.abs(value[1]) <= 90
}

function usableBounds(bounds: BBox): boolean {
  return position(bounds.slice(0, 2)) && position(bounds.slice(2)) &&
    bounds[0] <= bounds[2] && bounds[1] <= bounds[3] &&
    (bounds[0] < bounds[2] || bounds[1] < bounds[3])
}

function boundsFor(geometry: Geometry): BBox | undefined {
  const bounds: BBox = [Infinity, Infinity, -Infinity, -Infinity]
  function walk(value: unknown) {
    if (position(value)) {
      bounds[0] = Math.min(bounds[0], value[0]); bounds[1] = Math.min(bounds[1], value[1])
      bounds[2] = Math.max(bounds[2], value[0]); bounds[3] = Math.max(bounds[3], value[1])
    } else if (Array.isArray(value)) value.forEach(walk)
  }
  function visit(value: Geometry) {
    if (value.type === 'GeometryCollection') value.geometries.forEach(visit)
    else walk(value.coordinates)
  }
  visit(geometry)
  return usableBounds(bounds) ? bounds : undefined
}

type Props = {
  map: MapInstance | null
  areaID?: number
  boundaryCode: string
  label?: string
}

export function MapSearchControl(props: Props) {
  return <MapSearchWorkspace key={props.boundaryCode + ':' + (props.areaID ?? 0)} {...props} />
}

function MapSearchWorkspace({ map, areaID = 0, boundaryCode, label = 'Tìm trên bản đồ' }: Props) {
  const inputID = useId()
  const [query, setQuery] = useState('')
  const [items, setItems] = useState<Suggestion[]>([])
  const [available, setAvailable] = useState(true)
  const [loading, setLoading] = useState(false)
  const [searching, setSearching] = useState(false)
  const [searched, setSearched] = useState(false)
  const [message, setMessage] = useState('')
  const [open, setOpen] = useState(false)
  const [polygon, setPolygon] = useState<Polygon | MultiPolygon | null>(null)
  const [placeSelected, setPlaceSelected] = useState(false)
  const selectedLabel = useRef('')
  const suppressFocus = useRef(false)
  const marker = useRef<Marker | null>(null)
  const suggest = useRef<AbortController | null>(null)
  const resolve = useRef<AbortController | null>(null)
  const input = useRef<HTMLInputElement>(null)
  const resultBox = useRef<HTMLDivElement>(null)
  const [attempt, setAttempt] = useState(0)

  function focusInputWithoutOpen() {
    suppressFocus.current = true
    input.current?.focus()
    suppressFocus.current = false
  }

  useEffect(() => {
    setLoading(false)
    setSearching(false)
    setPolygon(null)
    setPlaceSelected(false)
    return () => {
      suggest.current?.abort()
      resolve.current?.abort()
      marker.current?.remove()
      marker.current = null
    }
  }, [map, areaID, boundaryCode])

  useEffect(() => {
    if (!map || !polygon) return
    const sourceID = 'map-search-polygon-' + inputID
    const fillID = sourceID + '-fill'
    const outlineID = sourceID + '-outline'
    const feature: Feature<Polygon | MultiPolygon> = { type: 'Feature', geometry: polygon, properties: {} }
    let installing = false
    let disposed = false
    function install() {
      if (disposed || installing) return
      installing = true
      try {
        if (!map?.isStyleLoaded()) return
        if (!map.getSource(sourceID)) map.addSource(sourceID, { type: 'geojson', data: feature })
        if (!map.getLayer(fillID)) map.addLayer({
          id: fillID, source: sourceID, type: 'fill', paint: {
            'fill-color': '#057edd', 'fill-opacity': 0.13,
          },
        })
        if (!map.getLayer(outlineID)) map.addLayer({
          id: outlineID, source: sourceID, type: 'line', paint: {
            'line-color': '#075bba', 'line-width': 3, 'line-opacity': 1,
            'line-dasharray': [2, 1],
          },
        })
      } catch {
        // A subsequent styledata/load can retry if the style is still changing.
      } finally {
        installing = false
      }
    }
    map.on('styledata', install)
    map.on('load', install)
    map.on('idle', install)
    install()
    return () => {
      disposed = true
      map.off('styledata', install)
      map.off('load', install)
      map.off('idle', install)
      try {
        if (map.getLayer(outlineID)) map.removeLayer(outlineID)
        if (map.getLayer(fillID)) map.removeLayer(fillID)
        if (map.getSource(sourceID)) map.removeSource(sourceID)
      } catch {
        // The parent may already have disposed the whole map.
      }
    }
  }, [map, polygon, inputID])

  useEffect(() => {
    const text = query.trim()
    if (!map || !open || text.length < 3 || text === selectedLabel.current) {
      setSearching(false)
      return
    }
    setSearching(true)
    setItems([])
    setSearched(false)
    setMessage('')
    const request = new AbortController()
    suggest.current = request
    const timer = window.setTimeout(() => {
      const center = map.getCenter()
      const lng = ((center.lng + 180) % 360 + 360) % 360 - 180
      const params = new URLSearchParams({ q: text, boundary_code: boundaryCode, area_id: String(areaID),
        focus_lat: String(center.lat), focus_lon: String(lng) })
      void search<Suggestions>('suggestions', params, request.signal).then(response => {
        if (request.signal.aborted) return
        setItems(response.items ?? [])
        setAvailable(response.place_available)
        setSearched(true)
      }).catch((error: unknown) => {
        if (!request.signal.aborted) setMessage(error instanceof Error ? error.message : 'Không tải được gợi ý.')
      }).finally(() => { if (!request.signal.aborted) setSearching(false) })
    }, 300)
    return () => { window.clearTimeout(timer); request.abort() }
  }, [open, query, map, areaID, boundaryCode, attempt])

  function clear() {
    suggest.current?.abort(); resolve.current?.abort()
    marker.current?.remove(); marker.current = null
    selectedLabel.current = ''
    setPolygon(null)
    setPlaceSelected(false)
    setQuery(''); setItems([]); setLoading(false); setSearching(false)
    setSearched(false); setAvailable(true); setMessage(''); setOpen(false)
    focusInputWithoutOpen()
  }

  async function select(item: Suggestion) {
    if (!map || loading) return
    suggest.current?.abort(); resolve.current?.abort()
    setSearching(false); setOpen(false); setLoading(true); setMessage('')
    selectedLabel.current = item.label.trim()
    setQuery(item.label)
    const request = new AbortController()
    resolve.current = request
    try {
      const params = new URLSearchParams({ boundary_code: boundaryCode, area_id: String(areaID) })
      if (item.kind === 'area' && item.area_id) params.set('target_area_id', String(item.area_id))
      else if (item.kind === 'place' && item.token) params.set('token', item.token)
      else throw new Error('Kết quả không đủ thông tin để mở trên bản đồ.')
      const data = await search<Resolved>('resolve', params, request.signal)
      if (request.signal.aborted) return
      if (!data.geometry) throw new Error('Kết quả không có hình học bản đồ.')
      if (data.geometry.type === 'Point') {
        const coordinates = data.geometry.coordinates
        if (!position(coordinates)) throw new Error('Vị trí trả về không hợp lệ.')
        setPolygon(null)
        marker.current?.remove()
        marker.current = new wemapgl.Marker().setLngLat([coordinates[0], coordinates[1]]).addTo(map)
        map.flyTo({ center: [coordinates[0], coordinates[1]], zoom: Math.min(17, Math.max(15, map.getZoom())) })
      } else {
        const bounds = data.bbox && usableBounds(data.bbox) ? data.bbox : boundsFor(data.geometry)
        if (!bounds) throw new Error('Kết quả chưa có ranh giới hợp lệ.')
        marker.current?.remove(); marker.current = null
        setPolygon(data.geometry.type === 'Polygon' || data.geometry.type === 'MultiPolygon' ? data.geometry : null)
        map.fitBounds([[bounds[0], bounds[1]], [bounds[2], bounds[3]]], { padding: 56, maxZoom: 16 })
      }
      setPlaceSelected(data.kind === 'place')
      setMessage('Đã mở trên bản đồ: ' + data.label)
      focusInputWithoutOpen()
    } catch (error) {
      if (!request.signal.aborted) {
        selectedLabel.current = ''
        setMessage(error instanceof Error ? error.message : 'Không mở được kết quả.')
      }
    } finally {
      if (!request.signal.aborted) setLoading(false)
    }
  }

  const groups = [
    { kind: 'area', label: 'Địa giới hành chính' },
    { kind: 'place', label: 'Địa chỉ và địa điểm' },
  ] as const

  return <div className="map-search-control" role="search" aria-label={label}
    onBlur={event => {
      if (!event.currentTarget.contains(event.relatedTarget)) { setOpen(false); setSearching(false) }
    }}
    onKeyDown={event => {
      if (event.key === 'Escape') { event.stopPropagation(); setOpen(false); setSearching(false); focusInputWithoutOpen() }
    }}>
    <label htmlFor={inputID}>{label}</label>
    <div className="map-search-input">
      <input id={inputID} ref={input} type="search" value={query} maxLength={120}
        disabled={!map} autoComplete="off" placeholder="Tên xã, phường, địa chỉ…"
        aria-controls={inputID + '-results'} aria-describedby={inputID + '-status'}
        onKeyDown={event => {
          if (event.key === 'ArrowDown' && open) {
            const first = resultBox.current?.querySelector('button')
            if (first) { event.preventDefault(); first.focus() }
          }
        }}
        onFocus={() => { if (!suppressFocus.current && query.trim().length >= 3 && query.trim() !== selectedLabel.current && !loading) setOpen(true) }}
        onChange={event => {
          suggest.current?.abort(); resolve.current?.abort()
          const next = event.target.value
          selectedLabel.current = ''
          setQuery(next); setItems([]); setSearched(false); setLoading(false); setMessage('')
          setSearching(next.trim().length >= 3); setOpen(true)
        }} />
      {query && <button type="button" onClick={clear} aria-label="Xóa tìm kiếm">×</button>}
    </div>
    <p id={inputID + '-status'} role="status" aria-live="polite">{loading ? 'Đang mở vị trí…' : searching ? 'Đang tìm…' : message || (query.trim().length > 0 && query.trim().length < 3 ? 'Nhập ít nhất 3 ký tự.' : '')}</p>
    {placeSelected && <small style={{ color: '#526d60' }}>Nguồn địa điểm: VIETMAP</small>}
    <div id={inputID + '-results'} ref={resultBox} className="map-search-results" hidden={!open || query.trim().length < 3}>
      {groups.map(group => {
        const matches = items.filter(item => item.kind === group.kind)
        if (matches.length === 0) return null
        return <section key={group.kind} aria-label={group.label}>
          <strong>{group.label}</strong>{group.kind === 'place' && <small>Nguồn: VIETMAP</small>}<ul>{matches.map((item, index) => <li key={item.token ?? item.area_id ?? index}>
            <button type="button" onClick={() => void select(item)}>
              <span>{item.label}</span>{item.subtitle && <small>{item.subtitle}</small>}
            </button>
          </li>)}</ul>
        </section>
      })}
      {searched && !searching && !items.length && <p>Không tìm thấy kết quả phù hợp.</p>}
      {searched && !available && <p>Tạm thời chưa có tìm kiếm địa chỉ và địa điểm.</p>}
      {!searching && !searched && message && <button type="button" onClick={() => {
        setMessage(''); setSearching(true); setAttempt(value => value + 1)
      }}>Thử lại</button>}
    </div>
  </div>
}
