/**
 * Hai bản đồ chuyên đề OSM dùng chung cho Việt Nam, tỉnh/thành và xã/phường.
 *
 * Input: địa bàn đang xem và WeMap token.
 * Output: danh mục/số lượng đối tượng OSM và bản đồ riêng cho hạ tầng, tài
 * nguyên thiên nhiên.
 * Logic lõi: catalog và summary chỉ tải một lần, sau đó được chia theo group;
 * mỗi bản đồ chỉ truy vấn feature thuộc group của chính nó theo viewport.
 * Thư viện: React, geography/osm API và MarketMap.
 */
import { useEffect, useMemo, useState } from 'react'
import { Link, useLocation, useSearchParams } from 'react-router'

import { getOSMProjection } from '../api/geographyApi'
import { getOSMSummary, listArchivedOSMSnapshots, listOSMLayers } from '../api/osmApi'
import type { ArchivedOSMSnapshot } from '../api/osmApi'
import type { AdminAreaDetail, OSMProjectionMetadata } from '../types/geography'
import type {
  OSMLayerDefinition,
  OSMLayerGroup,
  OSMSummary,
  OSMSummaryItem,
} from '../types/osm'
import { localizedDate, OSM_SNAPSHOT_PARAM } from '../utils/temporalSelection'
import { MarketMap } from './MarketMap'

type AreaSpatialSectionsProps = { accessToken: string; group?: OSMLayerGroup } & (
  | { area: AdminAreaDetail; nationalBoundaryCode?: never }
  | { area?: never; nationalBoundaryCode: string }
)

const GROUP_CONTENT: Record<
  OSMLayerGroup,
  { eyebrow: string; title: string; description: string }
> = {
  infrastructure: {
    eyebrow: 'Cơ sở hạ tầng',
    title: 'Mạng lưới kết nối và tiện ích công cộng',
    description:
      'Quan sát đường trục chính, đường sắt, sân bay, cảng, khu công nghiệp, bệnh viện và cơ sở giáo dục được tổng hợp từ OpenStreetMap.',
  },
  natural_resource: {
    eyebrow: 'Tài nguyên thiên nhiên',
    title: 'Tài nguyên và điều kiện tự nhiên',
    description:
      'Liệt kê và định vị sông suối, mặt nước, đất ngập nước, hang động, đỉnh núi, bãi biển, khu bảo tồn và điểm khoáng sản từ OpenStreetMap.',
  },
}

const GROUPS: OSMLayerGroup[] = ['infrastructure', 'natural_resource']
const LOCAL_TRANSPORT_TYPES = new Set<string>(['local_road', 'alley', 'service_road', 'path'])

const numberFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

function metricLabel(
  layer: OSMLayerDefinition,
  item?: OSMSummaryItem,
): string {
  if (!item || item.feature_count <= 0) return 'Chưa ghi nhận'
  const count = `${numberFormatter.format(item.feature_count)} đối tượng`
  if (layer.measurement === 'length_km') {
    return item.length_km == null ? count : `${numberFormatter.format(item.length_km)} km`
  }
  if (layer.measurement === 'area_km2') {
    return item.area_km2 == null ? count : `${numberFormatter.format(item.area_km2)} km²`
  }
  if (layer.measurement === 'count_area') {
    const area = item.area_km2 ?? 0
    return area > 0
      ? `${count} · ${numberFormatter.format(area)} km²`
      : count
  }
  return `${numberFormatter.format(item.feature_count)} địa điểm`
}

export function AreaSpatialSections({
  accessToken,
  area,
  nationalBoundaryCode,
  group: selectedGroup,
}: AreaSpatialSectionsProps) {
  const [searchParams, setSearchParams] = useSearchParams()
  const { pathname, hash } = useLocation()
  const requestedSnapshot = searchParams.get(OSM_SNAPSHOT_PARAM) ?? searchParams.get('data_as_of')
  const currentSearch = new URLSearchParams(searchParams)
  currentSearch.delete(OSM_SNAPSHOT_PARAM)
  currentSearch.delete('data_as_of')
  const currentMapURL = pathname + (currentSearch.size ? '?' + currentSearch.toString() : '') + hash
  const areaID = area?.id
  // Local roads are available on both province and ward maps; the API enforces minimum zoom.
  const showLocalTransport = area?.admin_level === 1 || area?.admin_level === 3
  const areaBoundaryCode = area?.boundary_code
  const areaName = area?.full_name ?? 'Việt Nam'
  const projectionBoundary = areaBoundaryCode ?? nationalBoundaryCode ?? ''
  const [projectionState, setProjectionState] = useState<{ boundary: string; value: OSMProjectionMetadata | null } | null>(null)
  const projection = projectionState?.boundary === projectionBoundary ? projectionState.value : undefined
  const [snapshotState, setSnapshotState] = useState<{ boundary: string; items: ArchivedOSMSnapshot[] } | null>(null)
  const archiveItems = snapshotState?.boundary === projectionBoundary ? snapshotState.items : []
  const snapshotOptions = archiveItems.map((item) => ({
    ...item,
    value: archiveItems.filter((other) => other.observed_at === item.observed_at).length === 1
      ? item.observed_at
      : String(item.id),
  }))
  const matchedSnapshot = snapshotOptions.find((item) => item.value === requestedSnapshot || String(item.id) === requestedSnapshot)
  const [layers, setLayers] = useState<OSMLayerDefinition[] | null>(null)
  const [summary, setSummary] = useState<OSMSummary | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [summaryError, setSummaryError] = useState<string | null>(null)

  useEffect(() => {
    if (!projectionBoundary) return
    const controller = new AbortController()
    void listArchivedOSMSnapshots(projectionBoundary, controller.signal)
      .then((items) => {
        if (!controller.signal.aborted) setSnapshotState({ boundary: projectionBoundary, items })
      })
      .catch(() => {
        if (!controller.signal.aborted) setSnapshotState({ boundary: projectionBoundary, items: [] })
      })
    return () => controller.abort()
  }, [projectionBoundary])

  useEffect(() => {
    if (requestedSnapshot !== null || !projectionBoundary) return

    const controller = new AbortController()
    void getOSMProjection(projectionBoundary, controller.signal)
      .then((value) => {
        if (!controller.signal.aborted) setProjectionState({ boundary: projectionBoundary, value })
      })
      .catch(() => {
        if (!controller.signal.aborted) setProjectionState({ boundary: projectionBoundary, value: null })
      })

    return () => controller.abort()
  }, [projectionBoundary, requestedSnapshot])

  useEffect(() => {
    if (requestedSnapshot !== null) return

    const controller = new AbortController()
    setError(null)
    setLayers(null)
    listOSMLayers(controller.signal)
      .then((layerResult) => {
        if (controller.signal.aborted) return
        setLayers(layerResult
          .filter(layer => showLocalTransport || !LOCAL_TRANSPORT_TYPES.has(layer.code))
          .map(layer => showLocalTransport && (layer.code === 'local_road' || layer.code === 'alley')
            ? { ...layer, default_visible: true }
            : layer))
      })
      .catch((reason: unknown) => {
        if (!controller.signal.aborted) {
          setError(reason instanceof Error ? reason.message : 'Không tải được danh mục OpenStreetMap.')
        }
      })
    return () => controller.abort()
  }, [areaBoundaryCode, areaID, showLocalTransport, requestedSnapshot])

  // The full-area summary is independent of the map's viewport queries.
  useEffect(() => {
    setSummary(null)
    setSummaryError(null)
    if (requestedSnapshot !== null || areaID === undefined || areaBoundaryCode === undefined) return
    const controller = new AbortController()
    getOSMSummary(areaID, areaBoundaryCode, controller.signal)
      .then((result) => {
        if (!controller.signal.aborted) setSummary(result)
      })
      .catch((reason: unknown) => {
        if (!controller.signal.aborted) {
          setSummaryError(reason instanceof Error ? reason.message : 'Không tải được thống kê OpenStreetMap.')
        }
      })
    return () => controller.abort()
  }, [areaID, areaBoundaryCode, requestedSnapshot])

  const summaryByType = useMemo(
    () => new Map(summary?.items.map((item) => [item.feature_type, item]) ?? []),
    [summary],
  )

  return (
    <div className="area-spatial-sections">
      <aside className="spatial-sections-loading" aria-label="Thời điểm dữ liệu OpenStreetMap">
        {snapshotOptions.length > 1 && (
          <label>
            Bản chụp OSM cho chatbot{' '}
            <select
              value={matchedSnapshot?.value ?? requestedSnapshot ?? ''}
              onChange={(event) => {
                const next = new URLSearchParams(searchParams)
                next.delete('data_as_of')
                if (event.target.value) next.set(OSM_SNAPSHOT_PARAM, event.target.value)
                else next.delete(OSM_SNAPSHOT_PARAM)
                setSearchParams(next)
              }}
            >
              <option value="">Dữ liệu đang có</option>
              {requestedSnapshot && !matchedSnapshot && (
                <option value={requestedSnapshot}>Mốc yêu cầu: {localizedDate(requestedSnapshot)}</option>
              )}
              {snapshotOptions.map((item) => (
                <option key={item.id} value={item.value}>
                  {localizedDate(item.observed_at)} · {item.source_name}
                </option>
              ))}
            </select>
          </label>
        )}
        {requestedSnapshot !== null ? (
          <>
            <strong>Bản chụp OpenStreetMap: {requestedSnapshot ? localizedDate(matchedSnapshot?.observed_at ?? requestedSnapshot) : 'chưa có mốc hợp lệ'}</strong>
            <p>Mốc này được chuyển cho chatbot khi tra cứu OSM. Bản đồ chưa vẽ lớp lịch sử và không dùng lớp hiện hành thay thế.</p>
            <Link className="text-link" to={currentMapURL}>Xem dữ liệu OpenStreetMap hiện có</Link>
          </>
        ) : (
          <>
            <strong>Ngày ghi nhận OpenStreetMap: {projection?.observed_at
              ? localizedDate(projection.observed_at)
              : projection === undefined && projectionBoundary
                ? 'Đang kiểm tra…'
                : 'Chưa xác minh ngày snapshot'}</strong>
            <p>
              Ngày ghi nhận OpenStreetMap độc lập với thời gian hiệu lực địa giới.
              {area?.admin_level === 3 && !projection?.linked_admin_levels?.includes(3) && projection !== undefined
                ? ' Chưa xác minh bộ liên kết OSM cho cấp xã/phường.'
                : ''}
            </p>
          </>
        )}
      </aside>
      {requestedSnapshot === null && GROUPS.filter(group => !selectedGroup || group === selectedGroup).map((group) => {
        const content = GROUP_CONTENT[group]
        const groupLayers = layers?.filter((layer) => layer.group === group) ?? []
        const hasRecordedFeatures = groupLayers.some(
          (layer) => (summaryByType.get(layer.code)?.feature_count ?? 0) > 0,
        )

        return (
          <section
            id={`ban-do-${group === 'infrastructure' ? 'ha-tang' : 'tai-nguyen'}`}
            className={`spatial-theme-section spatial-theme-section-${group}`}
            key={group}
            aria-labelledby={`spatial-theme-title-${group}`}
          >
            <header className="spatial-theme-header">
              <div>
                <span className="eyebrow">{content.eyebrow}</span>
                <h2 id={`spatial-theme-title-${group}`}>{content.title}</h2>
                <p>{areaName} · {content.description}{showLocalTransport && group === 'infrastructure' ? ' Phóng to để xem đường dân sinh, ngõ hẻm, đường nội bộ và lối đi bộ.' : ''}</p>
              </div>
              <span className="spatial-theme-source">OpenStreetMap · không phải thống kê chính thức</span>
            </header>

            {error ? (
              <p className="spatial-sections-error">{error}</p>
            ) : !layers ? (
              <p className="spatial-sections-loading">Đang tải danh mục dữ liệu…</p>
            ) : (
              <>
                {area ? (
                  <>
                    {summaryError ? (
                      <p className="spatial-sections-error">{summaryError}</p>
                    ) : !summary ? (
                      <p className="spatial-sections-loading">Đang tải thống kê toàn địa phương… Bản đồ vẫn tải theo vùng đang xem.</p>
                    ) : null}
                    {summary && !hasRecordedFeatures && (
                      <p className="spatial-sections-loading">
                        Chưa có đối tượng thuộc nhóm này trong dữ liệu OpenStreetMap của {areaName}.
                      </p>
                    )}
                    <div className="spatial-metric-grid" aria-label={`Danh mục ${content.eyebrow}`}>
                      {groupLayers.map((layer) => (
                        <article key={layer.code}>
                          <i style={{ backgroundColor: layer.color }} aria-hidden="true" />
                          <span>{layer.name}</span>
                          <strong>{summary ? metricLabel(layer, summaryByType.get(layer.code)) : summaryError ? "Chưa tải được" : "Đang tải…"}</strong>
                        </article>
                      ))}
                    </div>
                  </>
                ) : (
                  <p className="spatial-sections-loading">
                    Dữ liệu hiển thị theo vùng bản đồ đang xem, không phải tổng toàn quốc. Hãy phóng to để xem thêm lớp và bấm vào đối tượng để xem chi tiết.
                  </p>
                )}

                <div className="spatial-theme-map-panel">
                  {accessToken ? (
                    <MarketMap
                      accessToken={accessToken}
                      focusedArea={area ?? null}
                      nationalBoundaryCode={nationalBoundaryCode}
                      visibleGroups={[group]}
                      layerCatalog={layers}
                      areaSummary={summary}
                    />
                  ) : (
                    <div className="map-unavailable">
                      Thiếu WEMAP_ACCESS_TOKEN nên chưa thể hiển thị bản đồ.
                    </div>
                  )}
                </div>
              </>
            )}
          </section>
        )
      })}
    </div>
  )
}
