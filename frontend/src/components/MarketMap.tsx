/**
 * Bản đồ chuyên đề WeMap hiển thị các feature OpenStreetMap theo viewport.
 *
 * Input: token, địa phương, nhóm lớp OSM và catalog/summary có thể dùng lại.
 * Output: bản đồ hạ tầng hoặc tài nguyên với bộ chọn lớp và thẻ chi tiết POI.
 * Logic lõi: camera giới hạn theo địa phương; bbox hiện tại quyết định dữ liệu
 * cần gọi API, debounce 120ms và hủy request cũ khi người dùng kéo/phóng to.
 * Thư viện: React, wemap-gl-js, GeoJSON và OSM API nội bộ.
 */
import { useEffect, useMemo, useRef, useState } from 'react'
import type { FeatureCollection, Geometry, MultiPolygon, Polygon } from 'geojson'
import wemapgl from 'wemap-gl-js'
import type { GeoJSONSource } from 'wemap-gl-js'
import 'wemap-gl-js/dist/wemap-gl.css'
import { MapSearchControl } from './MapSearchControl'

import { getOSMFeature, getOSMSummary, listOSMFeatures, listOSMLayers } from '../api/osmApi'
import type { AdminAreaDetail, MapBBox } from '../types/geography'
import type {
  OSMFeatureCollectionResult,
  OSMMapFeature,
  OSMFeatureDetail,
  OSMFeatureType,
  OSMLayerDefinition,
  OSMLayerGroup,
  OSMSummary,
} from '../types/osm'
import { OsmLayerControl } from './OsmLayerControl'
import { OsmViewportDirectory, getOsmFeatureFocus } from './OsmViewportDirectory'

// Keep national feature requests inside the Vietnam map region at low zoom.
const VIETNAM_QUERY_BOUNDS: MapBBox = [101, 6, 118, 24]
const SELECTED_SOURCE_ID = 'selected-admin-area'
const SELECTED_FILL_LAYER_ID = 'selected-admin-area-fill'
const SELECTED_LINE_LAYER_ID = 'selected-admin-area-line'
const OSM_SOURCE_ID = 'selected-osm-features'
const OSM_FILL_LAYER_ID = 'selected-osm-fill'
const OSM_LINE_LAYER_ID = 'selected-osm-line'
const OSM_POINT_LAYER_ID = 'selected-osm-point'

const EMPTY_SELECTED_AREA: FeatureCollection<Polygon | MultiPolygon> = {
  type: 'FeatureCollection',
  features: [],
}

const EMPTY_OSM_LAYER: FeatureCollection<Geometry> = {
  type: 'FeatureCollection',
  features: [],
}

interface MarketMapProps {
  accessToken: string
  focusedArea: AdminAreaDetail | null
  nationalBoundaryCode?: string
  visibleGroups?: OSMLayerGroup[]
  layerCatalog?: OSMLayerDefinition[]
  areaSummary?: OSMSummary | null
}

export function MarketMap({
  accessToken,
  focusedArea,
  nationalBoundaryCode,
  visibleGroups,
  layerCatalog,
  areaSummary,
}: MarketMapProps) {
  const containerRef = useRef<HTMLDivElement | null>(null)
  const mapRef = useRef<InstanceType<typeof wemapgl.Map> | null>(null)
  const [mapReady, setMapReady] = useState(false)
  const [layers, setLayers] = useState<OSMLayerDefinition[]>([])
  const [activeTypes, setActiveTypes] = useState<Set<OSMFeatureType>>(new Set())
  const [summary, setSummary] = useState<OSMSummary | null>(null)
  const [osmLoading, setOsmLoading] = useState(false)
  const [osmError, setOsmError] = useState<string | null>(null)
  const [osmTruncated, setOsmTruncated] = useState(false)
  const [viewportFeatures, setViewportFeatures] = useState<OSMMapFeature[]>([])
  const focusMarkerRef = useRef<InstanceType<typeof wemapgl.Marker> | null>(null)
  const [zoom, setZoom] = useState(4.6)
  const [selectedFeatureID, setSelectedFeatureID] = useState<number | null>(null)
  const [selectedFeature, setSelectedFeature] = useState<OSMFeatureDetail | null>(null)

  const activeTypeList = useMemo(
    () => Array.from(activeTypes).sort(),
    [activeTypes],
  )
  const visibleGroupKey = visibleGroups?.slice().sort().join(',') ?? 'all'

  useEffect(() => {
    if (!containerRef.current || mapRef.current) {
      return
    }

    const map = new wemapgl.Map({
      accessToken,
      container: containerRef.current,
      style: 'wemap://osm-bright/style.json',
      center: [106.4, 16.2],
      zoom: 4.6,
      minZoom: 3.5,
      maxZoom: 18,
    })

    mapRef.current = map
    const resizeObserver = new ResizeObserver(() => map.resize())
    resizeObserver.observe(containerRef.current)
    map.addControl(new wemapgl.NavigationControl(), 'top-right')
    map.addControl(new wemapgl.ScaleControl(), 'bottom-right')

    map.on('error', (event) => {
      console.error('WeMap error:', event.error)
    })

    map.on('load', () => {
      map.addSource(SELECTED_SOURCE_ID, {
        type: 'geojson',
        data: EMPTY_SELECTED_AREA,
      })

      map.addLayer({
        id: SELECTED_FILL_LAYER_ID,
        type: 'fill',
        source: SELECTED_SOURCE_ID,
        paint: {
          'fill-color': '#2563eb',
          'fill-opacity': 0.3,
        },
      })

      map.addLayer({
        id: SELECTED_LINE_LAYER_ID,
        type: 'line',
        source: SELECTED_SOURCE_ID,
        paint: {
          'line-color': '#1d4ed8',
          'line-width': 3,
        },
      })

      map.addSource(OSM_SOURCE_ID, {
        type: 'geojson',
        data: EMPTY_OSM_LAYER,
      })

      map.addLayer({
        id: OSM_FILL_LAYER_ID,
        type: 'fill',
        source: OSM_SOURCE_ID,
        filter: ['==', '$type', 'Polygon'],
        paint: {
          'fill-color': [
            'match', ['get', 'feature_type'],
            'airport', '#7c3aed',
            'port', '#0369a1',
            'water_body', '#0ea5e9',
            'wetland', '#0f766e',
            'beach', '#ca8a04',
            'protected_area', '#15803d',
            'mineral_site', '#b45309',
            '#64748b',
          ],
          'fill-opacity': 0.34,
          'fill-outline-color': '#ffffff',
        },
      })

      map.addLayer({
        id: OSM_LINE_LAYER_ID,
        type: 'line',
        source: OSM_SOURCE_ID,
        filter: ['==', '$type', 'LineString'],
        paint: {
          'line-color': [
            'match', ['get', 'feature_type'],
            'major_road', '#ea580c',
            'local_road', '#64748b',
            'alley', '#0f766e',
            'service_road', '#8b5cf6',
            'path', '#15803d',
            'railway', '#475569',
            'waterway', '#0284c7',
            '#64748b',
          ],
          'line-width': [
            'interpolate', ['linear'], ['zoom'],
            5, 1,
            10, 3,
            13, ['match', ['get', 'feature_type'], ['local_road', 'alley', 'service_road', 'path'], 1.2, 4.5],
            15, ['match', ['get', 'feature_type'], ['local_road', 'alley', 'service_road', 'path'], 2, 5],
            18, ['match', ['get', 'feature_type'], ['local_road', 'alley', 'service_road', 'path'], 4, 5],
          ],
          'line-opacity': 0.84,
        },
      })

      map.addLayer({
        id: OSM_POINT_LAYER_ID,
        type: 'circle',
        source: OSM_SOURCE_ID,
        filter: ['==', '$type', 'Point'],
        paint: {
          'circle-radius': [
            'interpolate', ['linear'], ['zoom'],
            5, 4,
            10, 7,
            14, 10,
          ],
          'circle-color': [
            'match', ['get', 'feature_type'],
            'airport', '#7c3aed',
            'port', '#0369a1',
            'railway', '#475569',
            'hospital', '#dc2626',
            'education', '#2563eb',
            'spring_waterfall', '#06b6d4',
            'cave', '#57534e',
            'peak', '#92400e',
            'beach', '#ca8a04',
            'mineral_site', '#b45309',
            '#64748b',
          ],
          'circle-stroke-color': '#ffffff',
          'circle-stroke-width': 2,
        },
      })

      map.on('mousemove', (event) => {
        const features = map.queryRenderedFeatures(event.point, {
          layers: [OSM_POINT_LAYER_ID, OSM_LINE_LAYER_ID, OSM_FILL_LAYER_ID],
        })
        map.getCanvas().style.cursor = features.length > 0 ? 'pointer' : ''
      })

      map.on('click', (event) => {
        const feature = map.queryRenderedFeatures(event.point, {
          layers: [OSM_POINT_LAYER_ID, OSM_LINE_LAYER_ID, OSM_FILL_LAYER_ID],
        })[0]
        const featureID = Number(feature?.id)
        if (Number.isSafeInteger(featureID) && featureID > 0) {
          focusMarkerRef.current?.remove()
          focusMarkerRef.current = null
          setSelectedFeatureID(featureID)
        }
      })

      setMapReady(true)
    })

    return () => {
      setMapReady(false)
      resizeObserver.disconnect()
      focusMarkerRef.current?.remove()
      focusMarkerRef.current = null
      map.remove()
      mapRef.current = null
    }
  }, [accessToken])

  useEffect(() => {
    if (layerCatalog) {
      const visibleLayers = visibleGroups
        ? layerCatalog.filter((layer) => visibleGroups.includes(layer.group))
        : layerCatalog
      setLayers(visibleLayers)
      setActiveTypes(new Set(
        visibleLayers
          .filter((layer) => layer.default_visible)
          .map((layer) => layer.code),
      ))
      return
    }

    const controller = new AbortController()
    listOSMLayers(controller.signal)
      .then((result) => {
        const visibleLayers = visibleGroups
          ? result.filter((layer) => visibleGroups.includes(layer.group))
          : result
        setLayers(visibleLayers)
        setActiveTypes(new Set(
          visibleLayers
            .filter((layer) => layer.default_visible)
            .map((layer) => layer.code),
        ))
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setOsmError(error instanceof Error ? error.message : 'Không tải được danh mục OSM')
        }
      })
    return () => controller.abort()
  }, [layerCatalog, visibleGroupKey])

  useEffect(() => {
    if (!focusedArea) {
      return
    }
    if (areaSummary !== undefined) {
      setSummary(areaSummary)
      return
    }
    const controller = new AbortController()
    getOSMSummary(focusedArea.id, focusedArea.boundary_code, controller.signal)
      .then(setSummary)
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setOsmError(error instanceof Error ? error.message : 'Không tải được thống kê OSM')
        }
      })
    return () => controller.abort()
  }, [areaSummary, focusedArea])

  useEffect(() => {
    const map = mapRef.current

    if (!map || !mapReady) {
      return
    }

    const source = map.getSource<GeoJSONSource>(SELECTED_SOURCE_ID)

    if (!focusedArea) {
      source?.setData(EMPTY_SELECTED_AREA)
      return
    }

    source?.setData({
      type: 'Feature',
      id: focusedArea.id,
      properties: {
        code: focusedArea.code,
        name: focusedArea.name,
        admin_type: focusedArea.admin_type,
      },
      geometry: focusedArea.geometry,
    })

    const [minLng, minLat, maxLng, maxLat] = focusedArea.bbox

    map.fitBounds(
      [
        [minLng, minLat],
        [maxLng, maxLat],
      ],
      {
        padding: 70,
        duration: 350,
        maxZoom: focusedArea.admin_level === 1 ? 9 : 16,
      },
    )
  }, [focusedArea, mapReady])

  useEffect(() => {
    const map = mapRef.current
    if (!map || !mapReady || (!focusedArea && nationalBoundaryCode === undefined) || layers.length === 0) return

    setViewportFeatures([])
    if (activeTypeList.length === 0) {
      map.getSource<GeoJSONSource>(OSM_SOURCE_ID)?.setData(EMPTY_OSM_LAYER)
      setOsmLoading(false)
      setOsmError(null)
      setOsmTruncated(false)
      return
    }

    let timer: ReturnType<typeof setTimeout> | undefined
    let controller: AbortController | undefined
    let lastCompletedKey: string | undefined

    const cancelPending = () => {
      if (timer) clearTimeout(timer)
      timer = undefined
      controller?.abort()
      controller = undefined
    }
    // A new camera movement invalidates the old viewport immediately. Keep the
    // previous geometry visible while moving, but never present it as the new list.
    const onMoveStart = () => {
      cancelPending()
      setOsmLoading(true)
    }
    const loadViewport = () => {
      cancelPending()
      setZoom(map.getZoom())
      setOsmLoading(true)
      timer = setTimeout(() => {
        timer = undefined
        // Initial fitBounds may still be animating; moveend will request the final extent.
        if (map.isMoving()) return
        const bounds = map.getBounds()
        if (!bounds) {
          setOsmLoading(false)
          return
        }
        const currentZoom = map.getZoom()
        setZoom(currentZoom)
        setOsmError(null)
        // The bbox is the extent of the actual map canvas, not the area polygon.
        const bbox: MapBBox = [bounds.getWest(), bounds.getSouth(), bounds.getEast(), bounds.getNorth()]
        if (!focusedArea) {
          bbox[0] = Math.max(bbox[0], VIETNAM_QUERY_BOUNDS[0])
          bbox[1] = Math.max(bbox[1], VIETNAM_QUERY_BOUNDS[1])
          bbox[2] = Math.min(bbox[2], VIETNAM_QUERY_BOUNDS[2])
          bbox[3] = Math.min(bbox[3], VIETNAM_QUERY_BOUNDS[3])
        }
        const visibleTypes = activeTypeList.filter(type =>
          currentZoom >= (layers.find(layer => layer.code === type)?.minimum_zoom ?? Infinity),
        )
        if (bbox[0] >= bbox[2] || bbox[1] >= bbox[3] || visibleTypes.length === 0) {
          map.getSource<GeoJSONSource>(OSM_SOURCE_ID)?.setData(EMPTY_OSM_LAYER)
          lastCompletedKey = undefined
          setViewportFeatures([])
          setOsmLoading(false)
          setOsmTruncated(false)
          return
        }
        const key = JSON.stringify([bbox, Math.floor(currentZoom), visibleTypes])
        if (key === lastCompletedKey) {
          setOsmLoading(false)
          return
        }
        const request = new AbortController()
        controller = request
        listOSMFeatures(
          {
            bbox,
            zoom: currentZoom,
            types: visibleTypes,
            areaID: focusedArea?.id,
            boundaryCode: focusedArea?.boundary_code ?? nationalBoundaryCode,
            limit: 2000,
          },
          request.signal,
        )
          .then((result: OSMFeatureCollectionResult) => {
            if (request.signal.aborted) return
            map.getSource<GeoJSONSource>(OSM_SOURCE_ID)?.setData({
              type: result.type,
              features: result.features,
            })
            lastCompletedKey = key
            setViewportFeatures(result.features)
            setOsmTruncated(result.meta.truncated)
          })
          .catch((error: unknown) => {
            if (!request.signal.aborted) {
              map.getSource<GeoJSONSource>(OSM_SOURCE_ID)?.setData(EMPTY_OSM_LAYER)
              lastCompletedKey = undefined
              setViewportFeatures([])
              setOsmTruncated(false)
              setOsmError(error instanceof Error ? error.message : 'Không tải được lớp OSM')
            }
          })
          .finally(() => {
            if (!request.signal.aborted) setOsmLoading(false)
          })
      }, 120)
    }

    loadViewport()
    map.on('movestart', onMoveStart)
    map.on('moveend', loadViewport)
    map.on('zoomend', loadViewport)
    map.on('resize', loadViewport)
    return () => {
      cancelPending()
      map.off('movestart', onMoveStart)
      map.off('moveend', loadViewport)
      map.off('zoomend', loadViewport)
      map.off('resize', loadViewport)
    }
  }, [activeTypeList, focusedArea, layers, mapReady, nationalBoundaryCode])

  useEffect(() => {
    if (selectedFeatureID === null) {
      return
    }
    setSelectedFeature(null)
    const controller = new AbortController()
    getOSMFeature(selectedFeatureID, controller.signal)
      .then(feature => {
        if (!controller.signal.aborted) setSelectedFeature(feature)
      })
      .catch((error: unknown) => {
        if (!controller.signal.aborted) {
          setOsmError(error instanceof Error ? error.message : 'Không tải được chi tiết OSM')
        }
      })
    return () => controller.abort()
  }, [selectedFeatureID])

  const toggleLayer = (type: OSMFeatureType) => {
    setActiveTypes((current) => {
      const next = new Set(current)
      if (next.has(type)) next.delete(type)
      else next.add(type)
      return next
    })
  }

  const toggleLayerGroup = (types: OSMFeatureType[], enabled: boolean) => {
    setActiveTypes((current) => {
      const next = new Set(current)
      types.forEach((type) => {
        if (enabled) next.add(type)
        else next.delete(type)
      })
      return next
    })
  }

  const closeFeature = () => {
    focusMarkerRef.current?.remove()
    focusMarkerRef.current = null
    setSelectedFeatureID(null)
    setSelectedFeature(null)
  }

  const focusViewportFeature = (feature: OSMMapFeature) => {
    const map = mapRef.current
    const center = getOsmFeatureFocus(feature)
    if (!map || !center) return
    focusMarkerRef.current?.remove()
    focusMarkerRef.current = new wemapgl.Marker().setLngLat(center).addTo(map)
    setSelectedFeatureID(feature.id)
    containerRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    map.flyTo({ center, zoom: Math.min(18, Math.max(15, map.getZoom())), duration: 600 })
  }

  const searchBoundaryCode = focusedArea?.boundary_code ?? nationalBoundaryCode

  return (
    <div className="map-search-contained">
      {searchBoundaryCode && <div className="map-search-contained-header">
        <MapSearchControl map={mapReady ? mapRef.current : null} areaID={focusedArea?.id ?? 0} boundaryCode={searchBoundaryCode} />
      </div>}
      <div className="osm-map-shell">
      <div
        ref={containerRef}
        className="market-map"
        aria-label={
          visibleGroups?.[0] === 'infrastructure'
            ? 'Bản đồ cơ sở hạ tầng OpenStreetMap'
            : visibleGroups?.[0] === 'natural_resource'
              ? 'Bản đồ tài nguyên thiên nhiên OpenStreetMap'
              : 'Bản đồ dữ liệu OpenStreetMap'
        }
      />
      <OsmLayerControl
        layers={layers}
        activeTypes={activeTypes}
        summary={summary}
        zoom={zoom}
        loading={activeTypeList.length > 0 && osmLoading}
        error={osmError}
        truncated={activeTypeList.length > 0 && osmTruncated}
        onToggle={toggleLayer}
        onToggleGroup={toggleLayerGroup}
        groups={visibleGroups}
      />
      {selectedFeature && (
        <article className="osm-feature-card">
          <button type="button" onClick={closeFeature} aria-label="Đóng chi tiết">
            ×
          </button>
          <span>{layers.find((layer) => layer.code === selectedFeature.feature_type)?.name ?? selectedFeature.feature_type}</span>
          <strong>{selectedFeature.name || 'Chưa có tên'}</strong>
          {selectedFeature.subtype && <small>Phân loại: {selectedFeature.subtype}</small>}
          {selectedFeature.tags.surface && <small>Mặt đường: {selectedFeature.tags.surface}</small>}
          {selectedFeature.tags.width && <small>Chiều rộng (theo OSM): {selectedFeature.tags.width}</small>}
          {selectedFeature.tags.lanes && <small>Số làn: {selectedFeature.tags.lanes}</small>}
          {selectedFeature.tags.oneway === 'yes' && <small>Đường một chiều</small>}
          {selectedFeature.tags.access && <small>Quyền tiếp cận: {selectedFeature.tags.access}</small>}
          {selectedFeature.tags.operator && <small>Đơn vị: {selectedFeature.tags.operator}</small>}
          {(selectedFeature.tags.resource || selectedFeature.tags.mineral) && (
            <small>Tài nguyên: {selectedFeature.tags.resource || selectedFeature.tags.mineral}</small>
          )}
          {selectedFeature.tags.ele && <small>Độ cao: {selectedFeature.tags.ele} m</small>}
          {selectedFeature.tags.protection_title && (
            <small>Phân hạng bảo vệ: {selectedFeature.tags.protection_title}</small>
          )}
          {(selectedFeature.tags.abandoned === 'yes' ||
            selectedFeature.tags['abandoned:landuse'] ||
            selectedFeature.tags['abandoned:man_made'] ||
            selectedFeature.tags.disused === 'yes' ||
            selectedFeature.tags['disused:landuse'] ||
            selectedFeature.tags['disused:man_made']) && (
            <small>
              Trạng thái: {selectedFeature.tags.abandoned === 'yes' ||
                selectedFeature.tags['abandoned:landuse'] ||
                selectedFeature.tags['abandoned:man_made']
                ? 'Bỏ hoang'
                : 'Ngừng sử dụng'}
            </small>
          )}
          {selectedFeature.tags['addr:street'] && <small>Địa chỉ: {selectedFeature.tags['addr:street']}</small>}
          {selectedFeature.osm_url && (
            <a href={selectedFeature.osm_url} target="_blank" rel="noreferrer">Xem trên OpenStreetMap ↗</a>
          )}
        </article>
      )}
      </div>
      {focusedArea && (
        <OsmViewportDirectory
          features={viewportFeatures}
          layers={layers}
          activeTypes={activeTypes}
          loading={osmLoading}
          truncated={osmTruncated}
          error={osmError}
          onSelect={focusViewportFeature}
        />
      )}
    </div>
  )
}
