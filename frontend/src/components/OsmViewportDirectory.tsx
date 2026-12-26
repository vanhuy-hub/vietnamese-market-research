/** Directory of map objects returned by the current viewport request, not an area-wide inventory. */
import { useMemo, useState } from 'react'
import type { Geometry, Position } from 'geojson'
import type { OSMFeatureType, OSMLayerDefinition, OSMMapFeature } from '../types/osm'
import './OsmViewportDirectory.css'

const TRANSPORT_LINES = new Set<OSMFeatureType>([
  'major_road', 'local_road', 'alley', 'service_road', 'path', 'railway',
])
const PAGE_SIZE = 12

function validPosition(position: Position | undefined): [number, number] | null {
  if (!position || position.length < 2) return null
  const [lon, lat] = position
  return Number.isFinite(lon) && Number.isFinite(lat) && Math.abs(lon) <= 180 && Math.abs(lat) <= 90
    ? [lon, lat] : null
}

/** Use a real coordinate on the returned geometry; for areas/lines it is not an entrance or address. */
function geometryFocus(geometry: Geometry): [number, number] | null {
  switch (geometry.type) {
    case 'Point': return validPosition(geometry.coordinates)
    case 'MultiPoint':
    case 'LineString': return geometry.coordinates.map(validPosition).find(Boolean) ?? null
    case 'MultiLineString':
    case 'Polygon': return geometry.coordinates.flat().map(validPosition).find(Boolean) ?? null
    case 'MultiPolygon': return geometry.coordinates.flat(2).map(validPosition).find(Boolean) ?? null
    case 'GeometryCollection': return geometry.geometries.map(geometryFocus).find(Boolean) ?? null
  }
}

export function getOsmFeatureFocus(feature: OSMMapFeature): [number, number] | null {
  return geometryFocus(feature.geometry)
}

interface OsmViewportDirectoryProps {
  features: OSMMapFeature[]
  layers: OSMLayerDefinition[]
  activeTypes: Set<OSMFeatureType>
  loading: boolean
  truncated: boolean
  error?: string | null
  onSelect: (feature: OSMMapFeature) => void
}

function searchable(value: string): string {
  return value.toLocaleLowerCase('vi-VN').normalize('NFD').replace(/[\u0300-\u036f]/g, '').replace(/đ/g, 'd')
}

export function OsmViewportDirectory({
  features, layers, activeTypes, loading, truncated, error, onSelect,
}: OsmViewportDirectoryProps) {
  const [filter, setFilter] = useState<OSMFeatureType | 'all'>('all')
  const [query, setQuery] = useState('')
  const [page, setPage] = useState(1)
  const availableLayers = useMemo(() => layers.filter((layer) =>
    activeTypes.has(layer.code) && !TRANSPORT_LINES.has(layer.code)), [layers, activeTypes])
  const availableByType = useMemo(() => new Map(availableLayers.map((layer) => [layer.code, layer])), [availableLayers])
  const places = useMemo(() => {
    const unique = new Map<number, OSMMapFeature>()
    for (const feature of features) {
      if (availableByType.has(feature.properties.feature_type) && getOsmFeatureFocus(feature)) unique.set(feature.id, feature)
    }
    return [...unique.values()].sort((a, b) =>
      (availableByType.get(a.properties.feature_type)?.name ?? '').localeCompare(
        availableByType.get(b.properties.feature_type)?.name ?? '', 'vi') ||
      (a.properties.name ? 0 : 1) - (b.properties.name ? 0 : 1) ||
      (a.properties.name ?? '').localeCompare(b.properties.name ?? '', 'vi') || a.id - b.id)
  }, [features, availableByType])
  const currentFilter = filter !== 'all' && !availableByType.has(filter) ? 'all' : filter
  const matching = useMemo(() => places.filter((feature) =>
    (currentFilter === 'all' || feature.properties.feature_type === currentFilter) &&
    (!query.trim() || searchable(feature.properties.name ?? 'Chưa có tên').includes(searchable(query.trim())))),
  [places, currentFilter, query])
  const totalPages = Math.max(1, Math.ceil(matching.length / PAGE_SIZE))
  const shownPage = Math.min(page, totalPages)
  const counts = useMemo(() => {
    const result = new Map<OSMFeatureType, number>()
    places.forEach(({ properties }) => result.set(properties.feature_type, (result.get(properties.feature_type) ?? 0) + 1))
    return result
  }, [places])

  return (
    <section className="osm-viewport-directory" aria-label="Địa điểm trong vùng bản đồ">
      <header className="osm-directory-heading">
        <div>
          <h3>Địa điểm trong vùng bản đồ</h3>
          <p>Chỉ gồm đối tượng của các lớp đã bật và có trong kết quả vừa tải. Không liệt kê các đoạn đường giao thông.</p>
        </div>
        <strong>{loading ? 'Đang tải…' : error ? 'Chưa tải được' : `${places.length.toLocaleString('vi-VN')} đối tượng`}</strong>
      </header>
      <div className="osm-directory-controls">
        <label>
          Lớp dữ liệu
          <select value={currentFilter} onChange={(event) => { setFilter(event.target.value as OSMFeatureType | 'all'); setPage(1) }}>
            <option value="all">Tất cả lớp đã bật</option>
            {availableLayers.map((layer) => <option key={layer.code} value={layer.code}>
              {layer.name} ({loading || error ? "…" : counts.get(layer.code) ?? 0})
            </option>)}
          </select>
        </label>
        <label>
          Tên địa điểm
          <input value={query} onChange={(event) => { setQuery(event.target.value); setPage(1) }} placeholder="Nhập tên để lọc kết quả…" />
        </label>
      </div>
      {truncated && !loading && !error && <p className="osm-directory-notice">Kết quả bản đồ đang bị giới hạn. Phóng to để xem thêm địa điểm.</p>}
      {loading ? <p className="osm-directory-empty" role="status">Đang tải địa điểm cho vùng bản đồ…</p>
        : error ? <p className="osm-directory-notice" role="alert">Không tải được địa điểm trong vùng bản đồ: {error}</p>
        : matching.length === 0 ? <p className="osm-directory-empty">
          {availableLayers.length === 0 ? 'Hãy bật lớp địa điểm muốn xem trên bản đồ.' :
            'Không có địa điểm phù hợp trong vùng đã tải. Hãy phóng to để lớp đủ mức zoom hoặc thay đổi bộ lọc.'}
        </p> : (
          <>
            <div className="osm-directory-grid">
              {matching.slice((shownPage - 1) * PAGE_SIZE, shownPage * PAGE_SIZE).map((feature) => {
                const layer = availableByType.get(feature.properties.feature_type)
                const point = getOsmFeatureFocus(feature)
                if (!point || !layer) return null
                const formatCoord = (value: number) => value.toLocaleString('vi-VN', { maximumFractionDigits: 6, useGrouping: false })
                return <button type="button" key={feature.id} className="osm-directory-place" onClick={() => onSelect(feature)}>
                  <span className="osm-directory-type"><i style={{ backgroundColor: layer.color }} aria-hidden="true" />{layer.name}</span>
                  <strong>{feature.properties.name?.trim() || 'Chưa có tên trên OSM'}</strong>
                  <small>{feature.geometry.type === 'Point' ? 'Vị trí' : 'Điểm trên hình học'}: {formatCoord(point[1])}° vĩ, {formatCoord(point[0])}° kinh</small>
                  <span className="osm-directory-action">Xem trên bản đồ →</span>
                </button>
              })}
            </div>
            <div className="osm-directory-pagination">
              <button type="button" disabled={shownPage <= 1} onClick={() => setPage(shownPage - 1)}>Trước</button>
              <span>Trang {shownPage}/{totalPages} · {matching.length.toLocaleString('vi-VN')} kết quả</span>
              <button type="button" disabled={shownPage >= totalPages} onClick={() => setPage(shownPage + 1)}>Sau</button>
            </div>
          </>
        )}
      <small className="osm-directory-source">Nguồn: OpenStreetMap. Tọa độ đối tượng vùng/đường là điểm trên dữ liệu hình học đang hiển thị, không xác nhận vị trí cổng hay địa chỉ.</small>
    </section>
  )
}
