/**
 * Bản đồ choropleth toàn bộ tỉnh trong một boundary set.
 *
 * Màu được tính từ min/max API và ghi vào properties trước khi đưa cho WeMap.
 * Cách này giữ style expression đơn giản, đồng thời vẫn tô xám feature thiếu
 * dữ liệu. Click polygon chỉ chọn tỉnh; điều hướng hồ sơ được giữ ở UI cha.
 */
import { useEffect, useRef, useState } from 'react'
import type { FeatureCollection, Geometry } from 'geojson'
import type { MapBBox } from '../types/geography'
import wemapgl from 'wemap-gl-js'
import type { GeoJSONSource } from 'wemap-gl-js'
import 'wemap-gl-js/dist/wemap-gl.css'

import type {
  MarketMapFeatureProperties,
  MarketMapLayerResult,
} from '../types/market'

const SOURCE_ID = 'market-comparison-source'
const FILL_LAYER_ID = 'market-comparison-fill'
const LINE_LAYER_ID = 'market-comparison-line'
const NO_DATA_COLOR = '#d9e2dc'
const COLOR_SCALE = ['#e8f5e9', '#b8dfc2', '#72bd8a', '#2f8f58', '#145c37']

interface StyledProperties extends MarketMapFeatureProperties {
  fill_color: string
  is_selected: boolean
  is_focused: boolean
}

const EMPTY_LAYER: FeatureCollection<Geometry, StyledProperties> = {
  type: 'FeatureCollection',
  features: [],
}

interface MarketChoroplethMapProps {
  accessToken: string
  result: Pick<MarketMapLayerResult, 'statistics' | 'layer'> | null
  viewportBounds?: MapBBox
  focusedAreaID?: number
  ariaLabel?: string
  selectedAreaID: number | null
  onSelectArea: (areaID: number) => void
  onMapReady?: (map: InstanceType<typeof wemapgl.Map> | null) => void
}

function valueColor(
  value: number | null,
  minimum: number | null,
  maximum: number | null,
): string {
  if (value === null || minimum === null || maximum === null) {
    return NO_DATA_COLOR
  }

  if (maximum === minimum) {
    return COLOR_SCALE[COLOR_SCALE.length - 1]
  }

  const ratio = Math.max(0, Math.min(1, (value - minimum) / (maximum - minimum)))
  const index = Math.min(
    COLOR_SCALE.length - 1,
    Math.floor(ratio * COLOR_SCALE.length),
  )
  return COLOR_SCALE[index]
}

function styledLayer(
  result: Pick<MarketMapLayerResult, 'statistics' | 'layer'> | null,
  selectedAreaID: number | null,
  focusedAreaID?: number,
): FeatureCollection<Geometry, StyledProperties> {
  if (!result) return EMPTY_LAYER

  return {
    type: 'FeatureCollection',
    features: result.layer.features.flatMap((feature) => {
      if (!feature.geometry) return []

      return [
        {
          ...feature,
          geometry: feature.geometry,
          properties: {
            ...feature.properties,
            fill_color: valueColor(
              feature.properties.value,
              result.statistics.min,
              result.statistics.max,
            ),
            is_selected: feature.id === selectedAreaID,
            is_focused: feature.id === focusedAreaID,
          },
        },
      ]
    }),
  }
}

export function MarketChoroplethMap({
  accessToken,
  result,
  selectedAreaID,
  onSelectArea,
  onMapReady,
  viewportBounds,
  focusedAreaID,
  ariaLabel = 'Bản đồ so sánh giá trị chỉ tiêu giữa các tỉnh, thành phố',
}: MarketChoroplethMapProps) {
  const containerRef = useRef<HTMLDivElement | null>(null)
  const mapRef = useRef<InstanceType<typeof wemapgl.Map> | null>(null)
  const onSelectAreaRef = useRef(onSelectArea)
  const [mapReady, setMapReady] = useState(false)

  useEffect(() => {
    onSelectAreaRef.current = onSelectArea
  }, [onSelectArea])

  useEffect(() => {
    if (!containerRef.current || mapRef.current) return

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

    map.on('error', (event) => {
      console.error('WeMap market layer error:', event.error)
    })

    map.on('load', () => {
      map.addSource(SOURCE_ID, {
        type: 'geojson',
        data: EMPTY_LAYER,
      })

      map.addLayer({
        id: FILL_LAYER_ID,
        type: 'fill',
        source: SOURCE_ID,
        paint: {
          'fill-color': ['get', 'fill_color'],
          'fill-opacity': 0.78,
        },
      })

      map.addLayer({
        id: LINE_LAYER_ID,
        type: 'line',
        source: SOURCE_ID,
        paint: {
          'line-color': [
            'case',
            ['==', ['get', 'is_selected'], true],
            '#10281d',
            ['==', ['get', 'is_focused'], true],
            '#e65100',
            '#ffffff',
          ],
          'line-width': [
            'case',
            ['==', ['get', 'is_selected'], true],
            3,
            ['==', ['get', 'is_focused'], true],
            3,
            1.15,
          ],
        },
      })

      map.on('mousemove', (event) => {
        const features = map.queryRenderedFeatures(event.point, {
          layers: [FILL_LAYER_ID],
        })
        map.getCanvas().style.cursor = features.length > 0 ? 'pointer' : ''
      })

      map.on('click', (event) => {
        const feature = map.queryRenderedFeatures(event.point, {
          layers: [FILL_LAYER_ID],
        })[0]
        const areaID = Number(feature?.properties?.area_id)

        if (Number.isSafeInteger(areaID) && areaID > 0) {
          onSelectAreaRef.current(areaID)
        }
      })

      setMapReady(true)
      onMapReady?.(map)
    })

    return () => {
      setMapReady(false)
      onMapReady?.(null)
      map.remove()
      mapRef.current = null
    }
  }, [accessToken, onMapReady])

  useEffect(() => {
    const map = mapRef.current
    if (!map || !mapReady) return

    map.getSource<GeoJSONSource>(SOURCE_ID)?.setData(
      styledLayer(result, selectedAreaID, focusedAreaID),
    )
  }, [mapReady, result, selectedAreaID, focusedAreaID])

  useEffect(() => {
    const map = mapRef.current
    if (!map || !mapReady || !viewportBounds) return
    const [minLng, minLat, maxLng, maxLat] = viewportBounds
    if (![minLng, minLat, maxLng, maxLat].every(Number.isFinite) || minLng >= maxLng || minLat >= maxLat) return
    map.fitBounds([[minLng, minLat], [maxLng, maxLat]], { padding: 48, duration: 600, maxZoom: 11 })
  }, [mapReady, viewportBounds])

  return (
    <div
      ref={containerRef}
      className="market-comparison-map-canvas"
      aria-label={ariaLabel}
    />
  )
}

