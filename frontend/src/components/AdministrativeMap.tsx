/**
 * Bản đồ hành chính thuần túy của một địa phương.
 *
 * Input: địa phương đang xem và FeatureCollection ranh giới xã/phường.
 * Output: polygon cấp tỉnh, lớp cấp xã có hover/click và camera fit theo bbox.
 * Logic lõi: map chỉ khởi tạo một lần; dữ liệu route đổi thì cập nhật GeoJSON
 * source. Callback click được giữ trong ref để không phải khởi tạo lại WeMap.
 * Thư viện: React, wemap-gl-js và GeoJSON types.
 */
import { useEffect, useRef, useState } from 'react'
import type { FeatureCollection, MultiPolygon, Polygon } from 'geojson'
import wemapgl from 'wemap-gl-js'
import type { GeoJSONSource } from 'wemap-gl-js'
import 'wemap-gl-js/dist/wemap-gl.css'
import { MapSearchControl } from './MapSearchControl'

import type {
  AdminAreaDetail,
  WardBoundaryFeatureCollection,
  WardBoundaryProperties,
} from '../types/geography'

const AREA_SOURCE_ID = 'administrative-focused-area'
const AREA_FILL_LAYER_ID = 'administrative-focused-area-fill'
const AREA_LINE_LAYER_ID = 'administrative-focused-area-line'
const WARD_SOURCE_ID = 'administrative-wards'
const WARD_FILL_LAYER_ID = 'administrative-wards-fill'
const WARD_LINE_LAYER_ID = 'administrative-wards-line'
const SELECTED_WARD_FILL_LAYER_ID = 'administrative-selected-ward-fill'
const SELECTED_WARD_LINE_LAYER_ID = 'administrative-selected-ward-line'

const EMPTY_POLYGONS: FeatureCollection<Polygon | MultiPolygon> = {
  type: 'FeatureCollection',
  features: [],
}

interface AdministrativeMapProps {
  accessToken: string
  focusedArea: AdminAreaDetail
  wardBoundaries?: WardBoundaryFeatureCollection
  onWardOpen?: (ward: WardBoundaryProperties) => void
}

export function AdministrativeMap({
  accessToken,
  focusedArea,
  wardBoundaries,
  onWardOpen,
}: AdministrativeMapProps) {
  const containerRef = useRef<HTMLDivElement | null>(null)
  const mapRef = useRef<InstanceType<typeof wemapgl.Map> | null>(null)
  const onWardOpenRef = useRef(onWardOpen)
  const [mapReady, setMapReady] = useState(false)
  const [hoveredWard, setHoveredWard] = useState<string | null>(null)
  const [selectedWard, setSelectedWard] =
    useState<WardBoundaryProperties | null>(null)

  useEffect(() => {
    onWardOpenRef.current = onWardOpen
  }, [onWardOpen])

  useEffect(() => {
    if (!containerRef.current || mapRef.current) return

    const map = new wemapgl.Map({
      accessToken,
      container: containerRef.current,
      style: 'wemap://osm-bright/style.json',
      center: focusedArea.center,
      zoom: focusedArea.admin_level === 1 ? 7 : 11,
      minZoom: 3.5,
      maxZoom: 18,
    })

    mapRef.current = map
    const resizeObserver = new ResizeObserver(() => map.resize())
    resizeObserver.observe(containerRef.current)
    map.addControl(new wemapgl.NavigationControl(), 'top-right')
    map.addControl(new wemapgl.ScaleControl(), 'bottom-right')

    map.on('error', (event) => {
      console.error('WeMap administrative map error:', event.error)
    })

    map.on('load', () => {
      map.addSource(AREA_SOURCE_ID, {
        type: 'geojson',
        data: EMPTY_POLYGONS,
      })
      map.addLayer({
        id: AREA_FILL_LAYER_ID,
        type: 'fill',
        source: AREA_SOURCE_ID,
        paint: {
          'fill-color': '#166534',
          'fill-opacity': 0.09,
        },
      })
      map.addLayer({
        id: AREA_LINE_LAYER_ID,
        type: 'line',
        source: AREA_SOURCE_ID,
        paint: {
          'line-color': '#14532d',
          'line-width': 3,
        },
      })

      map.addSource(WARD_SOURCE_ID, {
        type: 'geojson',
        data: EMPTY_POLYGONS,
      })
      map.addLayer({
        id: WARD_FILL_LAYER_ID,
        type: 'fill',
        source: WARD_SOURCE_ID,
        paint: {
          'fill-color': [
            'match',
            ['get', 'admin_type'],
            'ward', '#0ea5e9',
            'commune', '#22c55e',
            'special_zone', '#f59e0b',
            '#14b8a6',
          ],
          'fill-opacity': 0.2,
        },
      })
      map.addLayer({
        id: WARD_LINE_LAYER_ID,
        type: 'line',
        source: WARD_SOURCE_ID,
        paint: {
          'line-color': '#ffffff',
          'line-width': 1.2,
        },
      })
      map.addLayer({
        id: SELECTED_WARD_FILL_LAYER_ID,
        type: 'fill',
        source: WARD_SOURCE_ID,
        filter: ['==', ['get', 'code'], ''],
        paint: {
          'fill-color': '#f59e0b',
          'fill-opacity': 0.46,
        },
      })
      map.addLayer({
        id: SELECTED_WARD_LINE_LAYER_ID,
        type: 'line',
        source: WARD_SOURCE_ID,
        filter: ['==', ['get', 'code'], ''],
        paint: {
          'line-color': '#92400e',
          'line-width': 4,
        },
      })

      map.on('mousemove', WARD_FILL_LAYER_ID, (event) => {
        map.getCanvas().style.cursor = 'pointer'
        const properties = event.features?.[0]?.properties as
          | WardBoundaryProperties
          | undefined
        setHoveredWard(properties?.full_name || properties?.name || null)
      })
      map.on('mouseleave', WARD_FILL_LAYER_ID, () => {
        map.getCanvas().style.cursor = ''
        setHoveredWard(null)
      })
      map.on('click', WARD_FILL_LAYER_ID, (event) => {
        const properties = event.features?.[0]?.properties as
          | WardBoundaryProperties
          | undefined
        if (properties?.code) setSelectedWard(properties)
      })

      setMapReady(true)
    })

    return () => {
      setMapReady(false)
      resizeObserver.disconnect()
      map.remove()
      mapRef.current = null
    }
  }, [accessToken])

  useEffect(() => {
    const map = mapRef.current
    if (!map || !mapReady) return

    map.getSource<GeoJSONSource>(AREA_SOURCE_ID)?.setData({
      type: 'Feature',
      id: focusedArea.id,
      properties: {
        code: focusedArea.code,
        name: focusedArea.name,
        admin_type: focusedArea.admin_type,
      },
      geometry: focusedArea.geometry,
    })
    map.getSource<GeoJSONSource>(WARD_SOURCE_ID)?.setData(
      wardBoundaries ?? EMPTY_POLYGONS,
    )

    const [minLng, minLat, maxLng, maxLat] = focusedArea.bbox
    map.fitBounds(
      [
        [minLng, minLat],
        [maxLng, maxLat],
      ],
      {
        padding: 58,
        duration: 850,
        maxZoom: focusedArea.admin_level === 1 ? 9 : 13,
      },
    )
  }, [focusedArea, mapReady, wardBoundaries])

  useEffect(() => {
    const map = mapRef.current
    if (!map || !mapReady) return

    map.setFilter(
      SELECTED_WARD_FILL_LAYER_ID,
      ['==', ['get', 'code'], selectedWard?.code ?? ''],
    )
    map.setFilter(
      SELECTED_WARD_LINE_LAYER_ID,
      ['==', ['get', 'code'], selectedWard?.code ?? ''],
    )
  }, [mapReady, selectedWard])

  const wardCount = wardBoundaries?.features.length ?? 0
  const isWardDetail = focusedArea.admin_level === 3

  return (
    <div className="map-search-contained">
      <div className="map-search-contained-header">
        <MapSearchControl map={mapReady ? mapRef.current : null} areaID={focusedArea.id} boundaryCode={focusedArea.boundary_code} />
      </div>
      <div className="administrative-map-shell">
      <div
        ref={containerRef}
        className="market-map"
        aria-label={`Bản đồ hành chính ${focusedArea.full_name}`}
      />
      <div className="administrative-map-status" aria-live="polite">
        <strong>{selectedWard?.full_name ?? hoveredWard ?? focusedArea.full_name}</strong>
        <span>{isWardDetail
          ? `Ranh giới ${focusedArea.full_name}`
          : selectedWard
          ? selectedWard.admin_type === 'ward'
            ? 'Phường thuộc địa phương đang xem'
            : selectedWard.admin_type === 'special_zone'
              ? 'Đặc khu thuộc địa phương đang xem'
              : 'Xã thuộc địa phương đang xem'
          : hoveredWard
            ? 'Nhấn để chọn và làm nổi ranh giới'
            : wardCount > 0
              ? `${wardCount} ranh giới cấp xã · rê chuột để xem tên`
              : 'Chưa có ranh giới cấp xã cho phiên bản địa giới này'}</span>
        {selectedWard && onWardOpen && (
          <button
            type="button"
            onClick={() => onWardOpenRef.current?.(selectedWard)}
          >
            Xem địa phương
          </button>
        )}
      </div>
      {!isWardDetail && (
        <div className="administrative-map-legend" aria-label="Chú giải hành chính">
          <span><i className="is-commune" />Xã</span>
          <span><i className="is-ward" />Phường</span>
          <span><i className="is-special-zone" />Đặc khu</span>
        </div>
      )}
      </div>
    </div>
  )
}
