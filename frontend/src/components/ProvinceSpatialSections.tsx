/**
 * Hai khu vực bản đồ chuyên đề OSM trong hồ sơ tỉnh.
 *
 * Input: tỉnh đang xem và WeMap token.
 * Output: danh mục/số lượng đối tượng OSM và bản đồ riêng cho hạ tầng, tài
 * nguyên thiên nhiên.
 * Logic lõi: catalog và summary chỉ tải một lần, sau đó được chia theo group;
 * mỗi bản đồ chỉ truy vấn feature thuộc group của chính nó theo viewport.
 * Thư viện: React, geography/osm API và MarketMap.
 */
import { useEffect, useMemo, useState } from 'react'

import { getOSMSummary, listOSMLayers } from '../api/osmApi'
import type { ProvinceDetail } from '../types/geography'
import type {
  OSMLayerDefinition,
  OSMLayerGroup,
  OSMSummary,
  OSMSummaryItem,
} from '../types/osm'
import { MarketMap } from './MarketMap'

interface ProvinceSpatialSectionsProps {
  accessToken: string
  province: ProvinceDetail
}

const GROUP_CONTENT: Record<
  OSMLayerGroup,
  { eyebrow: string; title: string; description: string }
> = {
  infrastructure: {
    eyebrow: 'Cơ sở hạ tầng',
    title: 'Mạng lưới kết nối và tiện ích công cộng',
    description:
      'Quan sát đường trục chính, đường sắt, sân bay, cảng, bệnh viện và cơ sở giáo dục được tổng hợp từ OpenStreetMap.',
  },
  natural_resource: {
    eyebrow: 'Tài nguyên thiên nhiên',
    title: 'Tài nguyên và điều kiện tự nhiên',
    description:
      'Liệt kê và định vị sông suối, mặt nước, đất ngập nước, hang động, đỉnh núi, bãi biển, khu bảo tồn và điểm khoáng sản từ OpenStreetMap.',
  },
}

const numberFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 1,
})

function metricLabel(
  layer: OSMLayerDefinition,
  item?: OSMSummaryItem,
): string {
  if (!item) return 'Chưa ghi nhận'
  if (layer.measurement === 'length_km') {
    return `${numberFormatter.format(item.length_km ?? 0)} km`
  }
  if (layer.measurement === 'area_km2') {
    return `${numberFormatter.format(item.area_km2 ?? 0)} km²`
  }
  if (layer.measurement === 'count_area') {
    const area = item.area_km2 ?? 0
    return area > 0
      ? `${numberFormatter.format(item.feature_count)} đối tượng · ${numberFormatter.format(area)} km²`
      : `${numberFormatter.format(item.feature_count)} đối tượng`
  }
  return `${numberFormatter.format(item.feature_count)} địa điểm`
}

export function ProvinceSpatialSections({
  accessToken,
  province,
}: ProvinceSpatialSectionsProps) {
  const [layers, setLayers] = useState<OSMLayerDefinition[] | null>(null)
  const [summary, setSummary] = useState<OSMSummary | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    const controller = new AbortController()
    setError(null)

    Promise.all([
      listOSMLayers(controller.signal),
      getOSMSummary(province.id, province.boundary_code, controller.signal),
    ])
      .then(([layerResult, summaryResult]) => {
        setLayers(layerResult)
        setSummary(summaryResult)
      })
      .catch((reason: unknown) => {
        if (!controller.signal.aborted) {
          setError(
            reason instanceof Error
              ? reason.message
              : 'Không tải được dữ liệu không gian OpenStreetMap.',
          )
        }
      })

    return () => controller.abort()
  }, [province.boundary_code, province.id])

  const summaryByType = useMemo(
    () => new Map(summary?.items.map((item) => [item.feature_type, item]) ?? []),
    [summary],
  )

  if (!accessToken) {
    return (
      <section className="spatial-sections-error">
        Thiếu WEMAP_ACCESS_TOKEN nên chưa thể hiển thị các bản đồ chuyên đề.
      </section>
    )
  }

  return (
    <div className="province-spatial-sections">
      {(['infrastructure', 'natural_resource'] as OSMLayerGroup[]).map((group) => {
        const content = GROUP_CONTENT[group]
        const groupLayers = layers?.filter((layer) => layer.group === group) ?? []

        return (
          <section
            className={`spatial-theme-section spatial-theme-section-${group}`}
            key={group}
            aria-labelledby={`spatial-theme-title-${group}`}
          >
            <header className="spatial-theme-header">
              <div>
                <span className="eyebrow">{content.eyebrow}</span>
                <h2 id={`spatial-theme-title-${group}`}>{content.title}</h2>
                <p>{content.description}</p>
              </div>
              <span className="spatial-theme-source">Nguồn: OpenStreetMap</span>
            </header>

            {error ? (
              <p className="spatial-sections-error">{error}</p>
            ) : !layers || !summary ? (
              <p className="spatial-sections-loading">Đang tải danh mục dữ liệu…</p>
            ) : (
              <>
                <div className="spatial-metric-grid" aria-label={`Danh mục ${content.eyebrow}`}>
                  {groupLayers.map((layer) => (
                    <article key={layer.code}>
                      <i style={{ backgroundColor: layer.color }} aria-hidden="true" />
                      <span>{layer.name}</span>
                      <strong>{metricLabel(layer, summaryByType.get(layer.code))}</strong>
                    </article>
                  ))}
                </div>

                <div className="spatial-theme-map-panel">
                  <MarketMap
                    accessToken={accessToken}
                    focusedArea={province}
                    visibleGroups={[group]}
                    layerCatalog={layers}
                    areaSummary={summary}
                  />
                </div>
              </>
            )}
          </section>
        )
      })}
    </div>
  )
}
