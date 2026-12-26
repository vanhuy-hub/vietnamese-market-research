import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router'
import wemapgl from 'wemap-gl-js'
import type { GeoJSONSource } from 'wemap-gl-js'
import 'wemap-gl-js/dist/wemap-gl.css'
import { MapSearchControl } from './MapSearchControl'

import { getProvinceBoundaryMap } from '../api/geographyApi'
import type {
  ProvinceBoundaryFeatureCollection,
  ProvinceBoundaryProperties,
} from '../types/geography'
import { provincePath } from '../utils/geographyPath'
import { pinDaNangFirst } from '../utils/provinceDisplayOrder'
import { useTemporalLink } from '../utils/temporalSelection'

const SOURCE_ID = 'national-admin-boundaries'
const FILL_ID = 'national-admin-fill'
const LINE_ID = 'national-admin-line'
const ACTIVE_ID = 'national-admin-selected'
const PROVINCE_COLOR = '#438b62'
const CITY_COLOR = '#2867b1'
const EMPTY_LAYER: ProvinceBoundaryFeatureCollection = {
  type: 'FeatureCollection',
  features: [],
}

function isCity(area: ProvinceBoundaryProperties): boolean {
  if (area.admin_type === 'province') return false
  return /(?:^|[_ -])(?:city|municipality)(?:$|[_ -])/i.test(area.admin_type) ||
    /^(?:thành phố|tp\.?\s)/iu.test(area.full_name.trim())
}

function ProvinceBoundaryMap({
  accessToken,
  layer,
  selectedCode,
  onSelect,
  onHover,
  onMapReady,
}: {
  accessToken: string
  layer: ProvinceBoundaryFeatureCollection
  selectedCode: string
  onSelect: (code: string) => void
  onHover: (code: string) => void
  onMapReady: (map: InstanceType<typeof wemapgl.Map> | null) => void
}) {
  const containerRef = useRef<HTMLDivElement>(null)
  const mapRef = useRef<InstanceType<typeof wemapgl.Map> | null>(null)
  const [ready, setReady] = useState(false)

  useEffect(() => {
    if (!containerRef.current) return
    const map = new wemapgl.Map({
      accessToken,
      container: containerRef.current,
      style: 'wemap://osm-bright/style.json',
      center: [106.4, 16.2],
      zoom: 4.45,
      minZoom: 3.5,
      maxZoom: 18,
    })
    mapRef.current = map
    map.addControl(new wemapgl.NavigationControl(), 'top-right')
    map.addControl(new wemapgl.ScaleControl(), 'bottom-right')

    map.on('load', () => {
      map.addSource(SOURCE_ID, { type: 'geojson', data: EMPTY_LAYER })
      map.addLayer({
        id: FILL_ID,
        type: 'fill',
        source: SOURCE_ID,
        paint: {
          'fill-color': ['case', ['==', ['get', 'is_city'], true], CITY_COLOR, PROVINCE_COLOR],
          'fill-opacity': 0.42,
        },
      })
      map.addLayer({
        id: LINE_ID,
        type: 'line',
        source: SOURCE_ID,
        paint: { 'line-color': '#275546', 'line-width': 1.2 },
      })
      map.addLayer({
        id: ACTIVE_ID,
        type: 'line',
        source: SOURCE_ID,
        filter: ['==', ['get', 'code'], ''],
        paint: { 'line-color': '#082f49', 'line-width': 3.5 },
      })
      map.on('mousemove', FILL_ID, (event) => {
        map.getCanvas().style.cursor = 'pointer'
        onHover(String(event.features?.[0]?.properties?.code ?? ''))
      })
      map.on('mouseleave', FILL_ID, () => {
        map.getCanvas().style.cursor = ''
        onHover('')
      })
      map.on('click', FILL_ID, (event) => {
        const code = event.features?.[0]?.properties?.code
        if (typeof code === 'string') onSelect(code)
      })
      setReady(true)
      onMapReady(map)
    })

    return () => {
      setReady(false)
      onMapReady(null)
      mapRef.current = null
      map.remove()
    }
  }, [accessToken, onHover, onSelect, onMapReady])

  useEffect(() => {
    if (!ready) return
    mapRef.current?.getSource<GeoJSONSource>(SOURCE_ID)?.setData({
      type: 'FeatureCollection',
      features: layer.features.map((feature) => ({
        ...feature,
        properties: { ...feature.properties, is_city: isCity(feature.properties) },
      })),
    })
  }, [layer, ready])

  useEffect(() => {
    if (!ready) return
    mapRef.current?.setFilter(ACTIVE_ID, ['==', ['get', 'code'], selectedCode])
  }, [ready, selectedCode])

  return (
    <div
      ref={containerRef}
      className="market-comparison-map-canvas"
      aria-label="Bản đồ ranh giới các tỉnh và thành phố trực thuộc trung ương"
    />
  )
}

export function NationalAdministrativeMapSection({
  accessToken,
  boundaryCode,
}: {
  accessToken: string
  boundaryCode: string
}) {
  const [layer, setLayer] = useState<ProvinceBoundaryFeatureCollection | null>(null)
  const [readyMap, setReadyMap] = useState<InstanceType<typeof wemapgl.Map> | null>(null)
  const temporalLink = useTemporalLink()
  const [error, setError] = useState('')
  const [selectedCode, setSelectedCode] = useState('')
  const [hoveredCode, setHoveredCode] = useState('')
  const selected = layer?.features.find((feature) => feature.properties.code === selectedCode)?.properties
  const hovered = layer?.features.find((feature) => feature.properties.code === hoveredCode)?.properties

  useEffect(() => {
    const controller = new AbortController()
    void getProvinceBoundaryMap(boundaryCode, controller.signal)
      .then((data) => {
        if (!controller.signal.aborted) setLayer(data)
      })
      .catch((cause: unknown) => {
        if (!controller.signal.aborted) {
          setError(cause instanceof Error ? cause.message : 'Không tải được ranh giới hành chính.')
        }
      })
    return () => controller.abort()
  }, [boundaryCode])

  return (
    <section className="home-map-section" aria-labelledby="home-map-title">
      <div className="home-map-heading">
        <div>
          <span className="eyebrow">Toàn cảnh quốc gia</span>
          <h2 id="home-map-title">Bản đồ hành chính Việt Nam</h2>
          <p>Bấm vào một tỉnh hoặc thành phố để xem tên và mở hồ sơ địa phương.</p>
        </div>
      </div>

      <div className="home-province-legend" aria-label="Chú giải bản đồ">
        <span><i className="is-province" aria-hidden="true" />Tỉnh</span>
        <span><i className="is-city" aria-hidden="true" />Thành phố trực thuộc trung ương</span>
      </div>

      {accessToken && !error && layer?.features.length !== 0 && <MapSearchControl map={readyMap} areaID={0} boundaryCode={boundaryCode} />}
      <div className="home-map-workspace">
        <div className="home-map-canvas">
          {error ? (
            <div className="home-map-empty is-error" role="alert">{error}</div>
          ) : layer && layer.features.length === 0 ? (
            <div className="home-map-empty">Phiên bản địa giới này chưa có ranh giới cấp tỉnh.</div>
          ) : accessToken ? (
            <ProvinceBoundaryMap
              accessToken={accessToken}
              layer={layer ?? EMPTY_LAYER}
              selectedCode={selectedCode}
              onSelect={setSelectedCode}
              onHover={setHoveredCode}
              onMapReady={setReadyMap}
            />
          ) : (
            <div className="home-map-empty">Thiếu WEMAP_ACCESS_TOKEN để hiển thị bản đồ.</div>
          )}
          {!error && !layer && <span className="home-map-loading" role="status">Đang tải ranh giới…</span>}
          {hovered && !error && (
            <span className="home-province-hover" aria-hidden="true">
              {hovered.full_name || hovered.name}
            </span>
          )}
          {selected && accessToken && (
            <div className="home-province-mobile-selection">
              <strong>{selected.full_name || selected.name}</strong>
              <Link className="text-link" to={temporalLink(provincePath(selected.code, selected.name))}>
                Mở hồ sơ
              </Link>
            </div>
          )}
        </div>

        <aside className="home-map-detail">
          <label className="home-province-select">
            <span>Chọn tỉnh, thành phố</span>
            <select
              value={selectedCode}
              disabled={!layer?.features.length}
              onChange={(event) => setSelectedCode(event.target.value)}
            >
              <option value="">Chọn địa phương</option>
              {pinDaNangFirst(layer?.features.map(({ properties }) => properties) ?? []).map((properties) => (
                <option key={properties.code} value={properties.code}>
                  {properties.full_name || properties.name}
                </option>
              ))}
            </select>
          </label>
          <div aria-live="polite">
            {selected ? (
              <>
                <span className="eyebrow">{isCity(selected) ? 'Thành phố trực thuộc trung ương' : 'Tỉnh'}</span>
                <h3>{selected.full_name || selected.name}</h3>
                <dl>
                  <div><dt>Mã hành chính</dt><dd>{selected.code}</dd></div>
                </dl>
              </>
            ) : (
              <p className="home-province-hint">Bấm trên bản đồ hoặc chọn từ danh sách.</p>
            )}
          </div>
          {selected && (
            <Link className="primary-button" to={temporalLink(provincePath(selected.code, selected.name))}>
              Mở hồ sơ địa phương
            </Link>
          )}
        </aside>
      </div>
    </section>
  )
}
