/** Enterprise directory and location map, scoped to one administrative boundary. */
import { useEffect, useMemo, useRef, useState } from 'react'
import type { FeatureCollection, MultiPolygon, Point, Polygon } from 'geojson'
import wemapgl from 'wemap-gl-js'
import type { GeoJSONSource } from 'wemap-gl-js'
import 'wemap-gl-js/dist/wemap-gl.css'
import { MapSearchControl } from './MapSearchControl'
import './EnterpriseDirectorySection.css'

import { getEnterpriseDirectory } from '../api/enterpriseApi'
import type { EnterpriseDirectory, EnterpriseLocation } from '../types/enterprise'
import type { AdminAreaDetail, WardBoundaryFeatureCollection } from '../types/geography'

type Area = Omit<AdminAreaDetail, 'geometry'> & { geometry: Polygon | MultiPolygon | null }
type PointGroup = { key: string; coords: [number, number]; items: EnterpriseLocation[] }
type Selection = { key: string; locationID?: number }

const AREA_SOURCE = 'enterprise-boundaries'
const WARD_SOURCE = 'enterprise-ward-boundaries'
const POINT_SOURCE = 'enterprise-points'
const POINT_LAYER = 'enterprise-points-circle'
const EMPTY: FeatureCollection<Point> = { type: 'FeatureCollection', features: [] }
const formatter = new Intl.NumberFormat('vi-VN')

// Stable colors follow the actual reported industry group, not geocoding confidence.
const UNKNOWN_INDUSTRY = 'Chưa phân nhóm ngành'
const MIXED_INDUSTRY_COLOR = '#334155'
const INDUSTRY_COLORS: Record<string, string> = {
  'nong, lam nghiep va thuy san': '#15803d',
  'thuong mai': '#b45309',
  'dich vu': '#7e22ce',
  'xay dung va thi cong ha tang': '#1d4ed8',
  'bat dong san': '#be185d',
  'cong nghiep che bien, che tao khac': '#0f766e',
  'nganh co khi - gia cong kim loai, sx chi tiet may': '#0369a1',
  'nganh co khi - che tao cau kien kim loai': '#c2410c',
  'nganh co khi - san xuat thep (cung ung cho nganh co khi xay dung)': '#475569',
  'nganh co khi - duc chi tiet, khuon mau': '#a21caf',
  'nganh co khi - che tao may moc, thiet bi': '#0e7490',
  'nganh dien tu, thiet bi dien': '#4338ca',
  'det may - da giay': '#be123c',
  'nganh o to': '#115e59',
  'khai khoang': '#713f12',
  'nang luong': '#a16207',
  'san xuat bao bi - bao bi nhua': '#6d28d9',
  'san xuat bao bi - bao bi giay': '#4d7c0f',
  'che bien thuc pham, do uong': '#047857',
  'san pham cong nghiep ho tro khac': '#9f1239',
  'cong nghiep cong nghe cao': '#3730a3',
}
const OTHER_COLORS = ['#2563eb', '#9333ea', '#c2410c', '#0f766e', '#a21caf', '#4d7c0f', '#0369a1', '#be123c']

function industryGroup(item: EnterpriseLocation): string {
  return item.industry_group?.trim() || UNKNOWN_INDUSTRY
}

function industryColor(group: string): string {
  if (group === UNKNOWN_INDUSTRY) return '#64748b'
  const key = fold(group).replace(/\s+/g, ' ')
  if (INDUSTRY_COLORS[key]) return INDUSTRY_COLORS[key]
  let hash = 0
  for (const character of key) hash = (Math.imul(hash, 31) + character.charCodeAt(0)) >>> 0
  return OTHER_COLORS[hash % OTHER_COLORS.length]
}

function isMixedIndustry(items: EnterpriseLocation[]): boolean {
  return new Set(items.map(item => fold(industryGroup(item)))).size > 1
}

function pointColor(items: EnterpriseLocation[]): string {
  return isMixedIndustry(items) ? MIXED_INDUSTRY_COLOR : industryColor(industryGroup(items[0]))
}

function needsLocationNote(item: EnterpriseLocation): boolean {
  return item.verification_status !== 'verified' || item.location_accuracy !== 'verified_exact'
}

function IndustryChip({ item }: { item: EnterpriseLocation }) {
  const group = industryGroup(item)
  return <span className="enterprise-industry-chip"><i className="enterprise-dot" style={{ backgroundColor: industryColor(group) }} />{group}</span>
}

function groupKey(item: EnterpriseLocation): string {
  return String(item.longitude) + ',' + String(item.latitude)
}

function pointGroups(items: EnterpriseLocation[]): PointGroup[] {
  const groups = new Map<string, PointGroup>()
  for (const item of items) {
    if (!Number.isFinite(item.longitude) || !Number.isFinite(item.latitude)) continue
    const key = groupKey(item)
    const existing = groups.get(key)
    if (existing) existing.items.push(item)
    else groups.set(key, { key, coords: [item.longitude, item.latitude], items: [item] })
  }
  return [...groups.values()]
}

function fields(item: EnterpriseLocation): [string, string][] {
  return [
    ['Mã số thuế', item.tax_code],
    ['Danh mục nguồn', (item.source_labels?.length ? item.source_labels : item.sources?.length ? item.sources : [item.source]).join(' · ')],
    ['Ngành nghề', item.industry_name || item.industry_group],
    ['Mã ngành', item.industry_code],
    ['Địa chỉ văn phòng (theo hồ sơ)', item.address],
    ['Xã/phường chứa tọa độ (không xác nhận địa chỉ)', item.ward_name],
    ['Năm bắt đầu sản xuất', item.production_start_year],
    ['Lao động (theo nguồn)', item.employees_raw],
    ['Diện tích mặt bằng (m², theo nguồn)', item.site_area_raw],
    ['Website', item.website],
    ['Trạng thái hoạt động', item.enterprise_status],
  ]
}

function SelectedEnterprisePanel({ group, selectedID, onSelect, onClose }: {
  group: PointGroup | null
  selectedID: number | undefined
  onSelect: (selection: Selection | null) => void
  onClose: () => void
}) {
  if (!group) {
    return <div className="enterprise-map-intro"><strong>Bản đồ doanh nghiệp</strong><span>Chọn một điểm theo màu nhóm ngành để xem hồ sơ doanh nghiệp.</span></div>
  }
  const active = group.items.find(item => item.location_id === selectedID) ?? group.items[0]
  return (
    <aside className="enterprise-map-detail" aria-label="Chi tiết doanh nghiệp được chọn">
      <header className="enterprise-map-detail-head">
        <div>
          <span className="enterprise-map-eyebrow">Điểm đang chọn</span>
          <strong>{formatter.format(group.items.length)} doanh nghiệp</strong>
          <small>{group.coords[1].toFixed(5)}, {group.coords[0].toFixed(5)}</small>
        </div>
        <button type="button" className="enterprise-map-close" aria-label="Đóng thông tin doanh nghiệp" onClick={onClose}>×</button>
      </header>
      {group.items.length > 1 && (
        <div className="enterprise-point-choices">
          <p>Chọn doanh nghiệp</p>
          {group.items.map((item, index) => (
            <button key={item.location_id} type="button" aria-pressed={item.location_id === active.location_id}
              className={'enterprise-point-choice' + (item.location_id === active.location_id ? ' is-active' : '')}
              onClick={() => onSelect({ key: group.key, locationID: item.location_id })}>
              <span className="enterprise-choice-number" style={{ backgroundColor: pointColor([item]) }}>{index + 1}</span>
              <span>{item.name}<small>{industryGroup(item)}</small></span>
            </button>
          ))}
          <small>Icon được tách trên màn hình để dễ chọn; mọi doanh nghiệp tại điểm này vẫn dùng cùng tọa độ gốc.</small>
        </div>
      )}
      <article className="enterprise-map-company" aria-live="polite">
        <IndustryChip item={active} />
        <h3>{active.name}</h3>
        <p>Điểm thuộc {active.ward_name}</p>
        {needsLocationNote(active) && <small className="enterprise-location-note">Vị trí tham khảo, có thể chưa khớp địa chỉ hồ sơ.</small>}
        <dl>
          {fields(active).filter(([, value]) => Boolean(value)).map(([label, value]) => (
            <div key={label}><dt>{label}</dt><dd>{value}</dd></div>
          ))}
        </dl>
      </article>
    </aside>
  )
}

// Screen-space offsets only: no jitter or replacement of persisted longitude/latitude.
function spiderOffset(index: number, count: number): [number, number] {
  const firstRing = Math.min(count, 8)
  const outer = index >= firstRing
  const ringIndex = outer ? index - firstRing : index
  const ringCount = outer ? count - firstRing : firstRing
  const radius = outer ? 94 : 50
  const angle = -Math.PI / 2 + 2 * Math.PI * ringIndex / ringCount + (outer ? 0.2 : 0)
  return [Math.cos(angle) * radius, Math.sin(angle) * radius]
}

function EnterpriseMap({ accessToken, area, wards, groups, selection, onSelect }: {
  accessToken: string
  area: Area
  wards?: WardBoundaryFeatureCollection
  groups: PointGroup[]
  selection: Selection | null
  onSelect: (selection: Selection | null) => void
}) {
  const container = useRef<HTMLDivElement | null>(null)
  const mapRef = useRef<InstanceType<typeof wemapgl.Map> | null>(null)
  const callback = useRef(onSelect)
  const [readyMap, setReadyMap] = useState<InstanceType<typeof wemapgl.Map> | null>(null)
  const selectedGroup = groups.find(item => item.key === selection?.key) ?? null
  const selectedID = selectedGroup?.items.find(item => item.location_id === selection?.locationID)?.location_id
    ?? selectedGroup?.items[0]?.location_id

  useEffect(() => { callback.current = onSelect }, [onSelect])

  useEffect(() => {
    if (!container.current) return
    const map = new wemapgl.Map({
      accessToken, container: container.current,
      style: 'wemap://osm-bright/style.json', center: area.center,
      zoom: area.admin_level === 3 ? 12 : 9, minZoom: 3.5, maxZoom: 18,
    })
    mapRef.current = map
    map.addControl(new wemapgl.NavigationControl(), 'top-right')
    map.addControl(new wemapgl.ScaleControl(), 'bottom-right')
    map.on('load', () => {
      const outline: FeatureCollection<Polygon | MultiPolygon> = {
        type: 'FeatureCollection',
        features: area.geometry ? [{ type: 'Feature', geometry: area.geometry, properties: {} }] : [],
      }
      map.addSource(AREA_SOURCE, { type: 'geojson', data: outline })
      map.addLayer({ id: AREA_SOURCE + '-fill', type: 'fill', source: AREA_SOURCE,
        paint: { 'fill-color': '#34a58c', 'fill-opacity': 0.07 } })
      map.addLayer({ id: AREA_SOURCE + '-line', type: 'line', source: AREA_SOURCE,
        paint: { 'line-color': '#087c66', 'line-width': 2.2 } })
      map.addSource(WARD_SOURCE, { type: 'geojson', data: wards ?? { type: 'FeatureCollection', features: [] } })
      map.addLayer({ id: WARD_SOURCE + '-line', type: 'line', source: WARD_SOURCE,
        paint: { 'line-color': '#779b90', 'line-opacity': 0.6, 'line-width': 1.15 } })
      map.addSource(POINT_SOURCE, { type: 'geojson', data: EMPTY })
      map.addLayer({ id: POINT_SOURCE + '-halo', type: 'circle', source: POINT_SOURCE,
        paint: {
          'circle-color': ['get', 'color'],
          'circle-radius': ['case', ['>', ['get', 'count'], 1], 24, 17],
          'circle-opacity': 0.24, 'circle-blur': 0.13,
        },
      })
      map.addLayer({ id: POINT_LAYER, type: 'circle', source: POINT_SOURCE,
        paint: {
          'circle-color': ['get', 'color'],
          'circle-radius': ['case', ['>', ['get', 'count'], 1], 17, 10],
          'circle-stroke-width': 3, 'circle-stroke-color': '#ffffff',
          'circle-opacity': 1,
        },
      })
      map.addLayer({ id: POINT_SOURCE + '-selected', type: 'circle', source: POINT_SOURCE,
        filter: ['==', ['get', 'key'], ''],
        paint: { 'circle-radius': ['case', ['>', ['get', 'count'], 1], 22, 15],
          'circle-color': 'rgba(0,0,0,0)', 'circle-stroke-color': '#183b5a', 'circle-stroke-width': 3 },
      })
      map.addLayer({ id: POINT_SOURCE + '-count', type: 'symbol', source: POINT_SOURCE,
        layout: {
          'text-field': ['case', ['>', ['get', 'count'], 1], ['to-string', ['get', 'count']], ''],
          'text-size': 13, 'text-allow-overlap': true,
        },
        paint: { 'text-color': '#ffffff' },
      })
      map.on('mousemove', (event) => {
        map.getCanvas().style.cursor = map.queryRenderedFeatures(event.point, { layers: [POINT_LAYER] }).length ? 'pointer' : ''
      })
      map.on('click', (event) => {
        const feature = map.queryRenderedFeatures(event.point, { layers: [POINT_LAYER] })[0]
        const key = feature?.properties?.key
        callback.current(typeof key === 'string' ? { key } : null)
      })
      setReadyMap(map)
    })
    return () => {
      setReadyMap(null)
      mapRef.current = null
      map.remove()
    }
  }, [accessToken, area, wards])

  useEffect(() => {
    const map = mapRef.current
    if (!map || map !== readyMap) return
    const collection: FeatureCollection<Point> = {
      type: 'FeatureCollection',
      features: groups.map(group => ({
        type: 'Feature',
        geometry: { type: 'Point', coordinates: group.coords },
        properties: { key: group.key, count: group.items.length, color: pointColor(group.items) },
      })),
    }
    map.getSource<GeoJSONSource>(POINT_SOURCE)?.setData(collection)
    if (area.admin_level === 1 && groups.length === 1) {
      map.easeTo({ center: groups[0].coords, zoom: 13, duration: 400 })
    } else if (area.admin_level === 1 && groups.length > 1) {
      const xs = groups.map(g => g.coords[0])
      const ys = groups.map(g => g.coords[1])
      map.fitBounds([[Math.min(...xs), Math.min(...ys)], [Math.max(...xs), Math.max(...ys)]], { padding: 70, maxZoom: 13, duration: 400 })
    } else {
      const [west, south, east, north] = area.bbox
      map.fitBounds([[west, south], [east, north]], { padding: 45, maxZoom: 14, duration: 400 })
    }
  }, [area, groups, readyMap])

  useEffect(() => {
    const map = mapRef.current
    if (!map || map !== readyMap) return
    map.setFilter(POINT_SOURCE + '-selected', ['==', ['get', 'key'], selectedGroup?.key ?? ''])
    if (!selectedGroup) return
    const width = map.getContainer().clientWidth
    const offset: [number, number] = width >= 800 ? [Math.min(200, width * 0.2), 0] : [0, 125]
    map.easeTo({ center: selectedGroup.coords, zoom: Math.max(map.getZoom(), 13), offset, duration: 350 })
  }, [readyMap, selectedGroup])

  useEffect(() => {
    const map = mapRef.current
    if (!map || map !== readyMap || !selectedGroup || selectedGroup.items.length <= 1) return
    const chosenIndex = selectedGroup.items.findIndex(item => item.location_id === selectedID)
    // At most 16 markers at once; all companies remain selectable in the panel.
    const start = Math.floor(Math.max(0, chosenIndex) / 16) * 16
    const visible = selectedGroup.items.slice(start, start + 16)
    const markers = visible.map((item, index) => {
      const [x, y] = spiderOffset(index, visible.length)
      const button = document.createElement('button')
      button.type = 'button'
      button.className = 'enterprise-spider-marker' + (item.location_id === selectedID ? ' is-active' : '')
      button.style.setProperty('--enterprise-marker-color', pointColor([item]))
      button.title = item.name + ' · ' + industryGroup(item)
      button.setAttribute('aria-label', String(start + index + 1) + '. ' + item.name)
      button.setAttribute('aria-pressed', String(item.location_id === selectedID))
      button.style.setProperty('--spider-length', Math.hypot(x, y) + 'px')
      button.style.setProperty('--spider-angle', (Math.atan2(-y, -x) * 180 / Math.PI) + 'deg')
      const label = document.createElement('span')
      label.textContent = String(start + index + 1)
      button.append(label)
      button.addEventListener('click', event => {
        event.stopPropagation()
        callback.current({ key: selectedGroup.key, locationID: item.location_id })
      })
      return new wemapgl.Marker({ element: button, anchor: 'center', offset: [x, y] })
        .setLngLat(selectedGroup.coords).addTo(map)
    })
    return () => { markers.forEach(marker => marker.remove()) }
  }, [readyMap, selectedGroup, selectedID])

  return (
    <>
      <div className="map-search-contained-header">
        <MapSearchControl map={readyMap} areaID={area.id} boundaryCode={area.boundary_code} />
      </div>
      <div className="enterprise-map-shell">
      <div ref={container} className="enterprise-map" aria-label={'Bản đồ doanh nghiệp ' + area.full_name} />
      <SelectedEnterprisePanel group={selectedGroup} selectedID={selectedID} onSelect={onSelect} onClose={() => onSelect(null)} />
      <button type="button" className="enterprise-map-reset" onClick={() => {
        onSelect(null)
        const [west, south, east, north] = area.bbox
        mapRef.current?.fitBounds([[west, south], [east, north]], { padding: 45, maxZoom: 14, duration: 400 })
      }}>Toàn địa bàn</button>
      </div>
    </>
  )
}


function fold(value: string): string {
  return value.toLocaleLowerCase('vi-VN').normalize('NFD').replace(/\p{Diacritic}/gu, '').replace(/đ/g, 'd')
}

export function EnterpriseDirectorySection({ area, accessToken, wards }: {
  area: Area
  accessToken: string
  wards?: WardBoundaryFeatureCollection
}) {
  const [state, setState] = useState<EnterpriseDirectory | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [retry, setRetry] = useState(0)
  const [query, setQuery] = useState('')
  const [industry, setIndustry] = useState('')
  const [wardCode, setWardCode] = useState('')
  const [selection, setSelection] = useState<Selection | null>(null)
  const [page, setPage] = useState(1)
  const mapPanelRef = useRef<HTMLDivElement | null>(null)

  useEffect(() => {
    const controller = new AbortController()
    getEnterpriseDirectory(area.id, area.boundary_code, controller.signal)
      .then(result => { if (!controller.signal.aborted) { setState(result); setError(null) } })
      .catch((reason: unknown) => {
        if (!controller.signal.aborted) setError(reason instanceof Error ? reason.message : 'Không tải được danh sách doanh nghiệp.')
      })
    return () => controller.abort()
  }, [area.id, area.boundary_code, retry])

  const items = state?.locations ?? []
  const industries = [...new Set(items.map(industryGroup))].sort((a, b) => a.localeCompare(b, 'vi-VN'))
  const wardOptions = [...new Map(items.map(item => [item.ward_code, item.ward_name]))]
  const filtered = useMemo(() => {
    const search = fold(query.trim())
    return (state?.locations ?? []).filter(item =>
      (!industry || industryGroup(item) === industry) &&
      (!wardCode || item.ward_code === wardCode) &&
      (!search || fold([item.name, item.tax_code, item.address, item.industry_name, item.industry_group].join(' ')).includes(search)),
    )
  }, [state, industry, wardCode, query])
  const groups = useMemo(() => pointGroups(filtered), [filtered])
  const activeLocationID = selection?.locationID ?? groups.find(group => group.key === selection?.key)?.items[0]?.location_id
  const pageCount = Math.max(1, Math.ceil(filtered.length / 10))
  const currentPage = Math.min(page, pageCount)
  const uniqueEnterprises = new Set(filtered.map(item => item.enterprise_id)).size
  const visibleIndustries = [...new Set(filtered.map(industryGroup))].sort((a, b) => a.localeCompare(b, 'vi-VN'))
  const hasMixedPoints = groups.some(group => isMixedIndustry(group.items))

  return (
    <section className="enterprise-directory-section" aria-labelledby="enterprise-directory-title">
      <header className="panel-heading">
        <div>
          <span className="eyebrow">Dữ liệu doanh nghiệp</span>
          <h2 id="enterprise-directory-title">Doanh nghiệp tại {area.full_name}</h2>
          <p>Khám phá danh sách và bản đồ doanh nghiệp theo nhóm ngành trong địa giới đang xem.</p>
        </div>
      </header>
      <p className="enterprise-source">Danh sách theo các nguồn đã nạp, không phải tổng điều tra doanh nghiệp. Xã/phường được xác định theo tọa độ; tọa độ có thể khác địa chỉ hồ sơ.</p>
      {error ? (
        <div className="enterprise-directory-empty" role="alert">{error} <button type="button" onClick={() => { setError(null); setState(null); setRetry(n => n + 1) }}>Thử lại</button></div>
      ) : !state ? (
        <p className="enterprise-directory-empty" role="status">Đang tải dữ liệu doanh nghiệp…</p>
      ) : (
        <>
          <div className="enterprise-totals">
            <div><span>Doanh nghiệp trong kết quả</span><strong>{formatter.format(uniqueEnterprises)}</strong></div>
            <div><span>Vị trí có dữ liệu</span><strong>{formatter.format(filtered.length)}</strong></div>
            <div><span>Điểm trên bản đồ</span><strong>{formatter.format(groups.length)}</strong></div>
          </div>
          {state.truncated && <p className="enterprise-data-warning">Chỉ hiển thị {formatter.format(items.length)} vị trí được trả về; không phải toàn bộ dữ liệu.</p>}
          {items.length === 0 ? (
            <p className="enterprise-directory-empty">Chưa có doanh nghiệp được gắn vị trí trong địa giới này. Không lấy dữ liệu từ bộ địa giới khác thay thế.</p>
          ) : (
            <>
              <div className="enterprise-filters">
                <label>Tìm doanh nghiệp<input type="search" placeholder="Tên, mã số thuế, địa chỉ…" value={query} onChange={e => { setQuery(e.target.value); setPage(1); setSelection(null) }} /></label>
                <label>Nhóm ngành<select value={industry} onChange={e => { setIndustry(e.target.value); setPage(1); setSelection(null) }}><option value="">Tất cả ngành</option>{industries.map(value => <option key={value}>{value}</option>)}</select></label>
                {area.admin_level === 1 && <label>Xã/phường chứa tọa độ<select value={wardCode} onChange={e => { setWardCode(e.target.value); setPage(1); setSelection(null) }}><option value="">Tất cả xã/phường</option>{wardOptions.map(([code, name]) => <option value={code} key={code}>{name}</option>)}</select></label>}
              </div>
              <div className="enterprise-workspace">
                <div ref={mapPanelRef} className="enterprise-map-panel">
                  {accessToken ? (
                    <EnterpriseMap accessToken={accessToken} area={area} wards={wards} groups={groups} selection={selection} onSelect={setSelection} />
                  ) : <div className="enterprise-directory-empty">Thiếu WEMAP_ACCESS_TOKEN. Vẫn có thể xem danh sách bên dưới.</div>}
                  <div className="enterprise-legend">
                    <strong>Nhóm ngành</strong>
                    {visibleIndustries.map(group => <span key={group}><i className="enterprise-dot" style={{ backgroundColor: industryColor(group) }} />{group}</span>)}
                    {hasMixedPoints && <span><i className="enterprise-dot" style={{ backgroundColor: MIXED_INDUSTRY_COLOR }} />Nhiều nhóm ngành cùng tọa độ</span>}
                    <small>Bấm điểm có số để tách và chọn từng doanh nghiệp theo màu nhóm ngành.</small>
                  </div>
                </div>
                <section className="enterprise-list" aria-label="Danh sách doanh nghiệp">
                  <div className="enterprise-list-heading"><h3>Danh sách doanh nghiệp theo tọa độ</h3><span>{formatter.format(filtered.length)} vị trí</span></div>
                  {filtered.length === 0 && <p className="enterprise-directory-empty">Không có doanh nghiệp khớp bộ lọc.</p>}
                  {filtered.slice((currentPage - 1) * 10, currentPage * 10).map(item => (
                    <article key={item.location_id} className={'enterprise-list-card' + (activeLocationID === item.location_id ? ' is-selected' : '')}>
                      <button type="button" className="enterprise-card-link" onClick={() => { setSelection({ key: groupKey(item), locationID: item.location_id }); if (accessToken) mapPanelRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }) }}>
                        <strong>{item.name}</strong>
                        <IndustryChip item={item} />
                        <small>Điểm thuộc {item.ward_name}</small>
                        <span>Địa chỉ hồ sơ: {item.address}</span>
                        {needsLocationNote(item) && <small className="enterprise-location-note">Vị trí tham khảo, chưa xác minh thực tế.</small>}
                      </button>
                      <details><summary>Thông tin chi tiết</summary><dl>{fields(item).filter(([, value]) => Boolean(value)).map(([name, value]) => <div key={name}><dt>{name}</dt><dd>{value}</dd></div>)}</dl></details>
                    </article>
                  ))}
                  {pageCount > 1 && <nav className="enterprise-pagination" aria-label="Phân trang doanh nghiệp"><button type="button" disabled={currentPage <= 1} onClick={() => setPage(currentPage - 1)}>Trước</button><span>Trang {currentPage}/{pageCount}</span><button type="button" disabled={currentPage >= pageCount} onClick={() => setPage(currentPage + 1)}>Sau</button></nav>}
                </section>
              </div>
              <small className="enterprise-source">Nguồn hồ sơ: các danh mục doanh nghiệp Đà Nẵng đã nhập (xem tên nguồn theo từng doanh nghiệp). Tọa độ theo nguồn geocoding của từng vị trí; không mặc định mọi điểm đều từ cùng nhà cung cấp. Không suy diễn ngày thành lập từ năm bắt đầu sản xuất.</small>
            </>
          )}
        </>
      )}
    </section>
  )
}
