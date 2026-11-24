/**
 * Bản đồ WeMap hiển thị một polygon địa giới lấy từ route detail API.
 *
 * Input: access token và AdminAreaDetail có geometry/bbox.
 * Output: bản đồ nền WeMap, lớp fill/line và camera fit theo địa phương.
 * Logic lõi: map chỉ khởi tạo một lần; khi route đổi địa phương thì cập nhật
 * GeoJSON source thay vì tạo lại map.
 * Thư viện: wemap-gl-js và type GeoJSON.
 */
import { useEffect, useRef, useState } from 'react'
import type { FeatureCollection, MultiPolygon, Polygon } from 'geojson'
import wemapgl from 'wemap-gl-js'
import type { GeoJSONSource } from 'wemap-gl-js'
import 'wemap-gl-js/dist/wemap-gl.css'

import type { AdminAreaDetail } from '../types/geography'

const SELECTED_SOURCE_ID = 'selected-admin-area'
const SELECTED_FILL_LAYER_ID = 'selected-admin-area-fill'
const SELECTED_LINE_LAYER_ID = 'selected-admin-area-line'

const EMPTY_SELECTED_AREA: FeatureCollection<Polygon | MultiPolygon> = {
  type: 'FeatureCollection',
  features: [],
}

interface MarketMapProps {
  accessToken: string
  focusedArea: AdminAreaDetail | null
}

export function MarketMap({ accessToken, focusedArea }: MarketMapProps) {
  const containerRef = useRef<HTMLDivElement | null>(null)
  const mapRef = useRef<InstanceType<typeof wemapgl.Map> | null>(null)
  const [mapReady, setMapReady] = useState(false)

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

    map.on('click', (event) => {
      console.table({
        longitude: event.lngLat.lng,
        latitude: event.lngLat.lat,
      })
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

      setMapReady(true)
    })

    return () => {
      setMapReady(false)
      map.remove()
      mapRef.current = null
    }
  }, [accessToken])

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

  return (
    <div
      ref={containerRef}
      className="market-map"
      aria-label="Bản đồ địa giới hành chính Việt Nam"
    />
  )
}
