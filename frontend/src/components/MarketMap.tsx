/**
 * Bản đồ chuyên đề WeMap hiển thị các feature OpenStreetMap theo viewport.
 *
 * Input: token, địa phương, nhóm lớp OSM và catalog/summary có thể dùng lại.
 * Output: bản đồ hạ tầng hoặc tài nguyên với bộ chọn lớp và thẻ chi tiết POI.
 * Logic lõi: camera giới hạn theo địa phương; bbox hiện tại quyết định dữ liệu
 * cần gọi API, debounce 300ms và hủy request cũ khi người dùng kéo/phóng to.
 * Thư viện: React, wemap-gl-js, GeoJSON và OSM API nội bộ.
 */
import { useEffect, useMemo, useRef, useState } from 'react'
import type { FeatureCollection, Geometry, MultiPolygon, Polygon } from 'geojson'
import wemapgl from 'wemap-gl-js'
import type { GeoJSONSource } from 'wemap-gl-js'
import 'wemap-gl-js/dist/wemap-gl.css'

import { getOSMFeature, getOSMSummary, listOSMFeatures, listOSMLayers } from '../api/osmApi'
import type { AdminAreaDetail, MapBBox } from '../types/geography'
import type {
  OSMFeatureCollectionResult,
  OSMFeatureDetail,
  OSMFeatureType,
  OSMLayerDefinition,
  OSMLayerGroup,
  OSMSummary,
} from '../types/osm'
import { OsmLayerControl } from './OsmLayerControl'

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
      maxZoom: 15,
    })

    mapRef.current = map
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
            'railway', '#475569',
            'waterway', '#0284c7',
            '#64748b',
          ],
          'line-width': [
            'interpolate', ['linear'], ['zoom'],
            5, 1,
            10, 3,
            14, 5,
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
          setSelectedFeature(null)
          setSelectedFeatureID(featureID)
        }
      })

      setMapReady(true)
    })

    return () => {
      setMapReady(false)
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
        duration: 900,
        maxZoom: focusedArea.admin_level === 1 ? 9 : 13,
      },
    )
  }, [focusedArea, mapReady])

  useEffect(() => {
    const map = mapRef.current
    if (!map || !mapReady || (!focusedArea && nationalBoundaryCode === undefined) || layers.length === 0) return

    if (activeTypeList.length === 0) {
      map.getSource<GeoJSONSource>(OSM_SOURCE_ID)?.setData(EMPTY_OSM_LAYER)
      setOsmLoading(false)
      setOsmError(null)
      setOsmTruncated(false)
      return
    }

    let timer: ReturnType<typeof setTimeout> | undefined
    let controller: AbortController | undefined

    const loadViewport = () => {
      if (timer) clearTimeout(timer)
      timer = setTimeout(() => {
        controller?.abort()
        const request = new AbortController()
        controller = request
        const bounds = map.getBounds()
        if (!bounds) return
        const currentZoom = map.getZoom()
        setZoom(currentZoom)
        setOsmError(null)
        const bbox: MapBBox = [bounds.getWest(), bounds.getSouth(), bounds.getEast(), bounds.getNorth()]
        if (!focusedArea) {
          bbox[0] = Math.max(bbox[0], VIETNAM_QUERY_BOUNDS[0])
          bbox[1] = Math.max(bbox[1], VIETNAM_QUERY_BOUNDS[1])
          bbox[2] = Math.min(bbox[2], VIETNAM_QUERY_BOUNDS[2])
          bbox[3] = Math.min(bbox[3], VIETNAM_QUERY_BOUNDS[3])
        }
        if (bbox[0] >= bbox[2] || bbox[1] >= bbox[3]) {
          map.getSource<GeoJSONSource>(OSM_SOURCE_ID)?.setData(EMPTY_OSM_LAYER)
          setOsmLoading(false)
          setOsmTruncated(false)
          return
        }
        setOsmLoading(true)

        listOSMFeatures(
          {
            bbox,
            zoom: currentZoom,
            types: activeTypeList,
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
            setOsmTruncated(result.meta.truncated)
          })
          .catch((error: unknown) => {
            if (!request.signal.aborted) {
              map.getSource<GeoJSONSource>(OSM_SOURCE_ID)?.setData(EMPTY_OSM_LAYER)
              setOsmTruncated(false)
              setOsmError(error instanceof Error ? error.message : 'Không tải được lớp OSM')
            }
          })
          .finally(() => {
            if (!request.signal.aborted) setOsmLoading(false)
          })
      }, 300)
    }

    loadViewport()
    map.on('moveend', loadViewport)
    map.on('zoomend', loadViewport)
    return () => {
      if (timer) clearTimeout(timer)
      controller?.abort()
      map.off('moveend', loadViewport)
      map.off('zoomend', loadViewport)
    }
  }, [activeTypeList, focusedArea, layers.length, mapReady, nationalBoundaryCode])

  useEffect(() => {
    if (selectedFeatureID === null) {
      return
    }
    const controller = new AbortController()
    getOSMFeature(selectedFeatureID, controller.signal)
      .then(setSelectedFeature)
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
    setSelectedFeatureID(null)
    setSelectedFeature(null)
  }

  return (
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
  )
}
