/**
 * Không gian so sánh thị trường giữa các tỉnh trong cùng boundary set.
 *
 * API map và ranking được tải độc lập: đổi trang ranking không tải lại GeoJSON
 * lớn. Chỉ tiêu/năm lấy từ hồ sơ đang xem nên không hard-code catalog ở FE.
 */
import { useEffect, useMemo, useState } from 'react'

import { getMarketMapLayer, getMarketRankings } from '../api/marketApi'
import type {
  IndicatorSource,
  MarketIndicatorSummary,
  MarketMapLayerResult,
  MarketRankingResult,
} from '../types/market'
import { preferredMarketIndicatorCode } from '../utils/marketIndicatorSelection'
import { MarketChoroplethMap } from './MarketChoroplethMap'
import { MapSearchControl } from './MapSearchControl'
import type wemapgl from 'wemap-gl-js'

const RANKING_PAGE_SIZE = 10
const CHOROPLETH_COLORS = ['#e8f5e9', '#b8dfc2', '#72bd8a', '#2f8f58', '#145c37']

interface MarketComparisonSectionProps {
  accessToken: string
  boundaryCode: string
  focusedAreaID: number
  focusedAreaName: string
  indicators: MarketIndicatorSummary[]
  years: number[]
}

const valueFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

const compactFormatter = new Intl.NumberFormat('vi-VN', {
  notation: 'compact',
  maximumFractionDigits: 1,
})

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError'
}

function originLabel(origin: IndicatorSource['data_origin']): string {
  switch (origin) {
    case 'harmonized': return 'Quy đổi địa giới'
    case 'derived_metric': return 'Chỉ tiêu hệ thống tính'
    case 'derived_score': return 'Điểm hỗ trợ quyết định'
    default: return 'Nguồn trực tiếp'
  }
}

export function MarketComparisonSection({
  accessToken,
  boundaryCode,
  focusedAreaID,
  focusedAreaName,
  indicators,
  years,
}: MarketComparisonSectionProps) {
  const preferredIndicatorCode = preferredMarketIndicatorCode(indicators)
  const [indicatorCode, setIndicatorCode] = useState(preferredIndicatorCode)
  const [year, setYear] = useState(years.at(-1) ?? 0)
  const [order, setOrder] = useState<'asc' | 'desc'>('desc')
  const [offset, setOffset] = useState(0)
  const [selectedAreaID, setSelectedAreaID] = useState<number | null>(focusedAreaID)
  const [readyMap, setReadyMap] = useState<InstanceType<typeof wemapgl.Map> | null>(null)
  const [mapResult, setMapResult] = useState<MarketMapLayerResult | null>(null)
  const [rankingResult, setRankingResult] = useState<MarketRankingResult | null>(null)

  const effectiveIndicatorCode = indicators.some(
    (indicator) => indicator.code === indicatorCode,
  )
    ? indicatorCode
    : preferredIndicatorCode
  const effectiveYear = years.includes(year) ? year : years.at(-1) ?? 0
  const mapRequestKey = `${boundaryCode}:${effectiveIndicatorCode}:${effectiveYear}`
  const rankingRequestKey = `${mapRequestKey}:${order}:${offset}`
  const [completedMapKey, setCompletedMapKey] = useState('')
  const [completedRankingKey, setCompletedRankingKey] = useState('')
  const [mapFailure, setMapFailure] = useState<{ key: string; message: string } | null>(null)
  const [rankingFailure, setRankingFailure] = useState<{
    key: string
    message: string
  } | null>(null)
  const mapLoading = completedMapKey !== mapRequestKey
  const rankingLoading = completedRankingKey !== rankingRequestKey
  const mapError = mapFailure?.key === mapRequestKey ? mapFailure.message : null
  const rankingError =
    rankingFailure?.key === rankingRequestKey ? rankingFailure.message : null

  useEffect(() => {
    if (!effectiveIndicatorCode || !effectiveYear || !boundaryCode) return

    const controller = new AbortController()

    void getMarketMapLayer(
      effectiveIndicatorCode,
      effectiveYear,
      boundaryCode,
      controller.signal,
    )
      .then((result) => {
        setMapResult(result)
        setMapFailure(null)
      })
      .catch((error: unknown) => {
        if (isAbortError(error)) return
        setMapFailure({
          key: mapRequestKey,
          message:
            error instanceof Error ? error.message : 'Không tải được lớp bản đồ.',
        })
      })
      .finally(() => {
        if (!controller.signal.aborted) setCompletedMapKey(mapRequestKey)
      })

    return () => controller.abort()
  }, [boundaryCode, effectiveIndicatorCode, effectiveYear, mapRequestKey])

  useEffect(() => {
    if (!effectiveIndicatorCode || !effectiveYear || !boundaryCode) return

    const controller = new AbortController()

    void getMarketRankings(
      effectiveIndicatorCode,
      effectiveYear,
      boundaryCode,
      order,
      RANKING_PAGE_SIZE,
      offset,
      controller.signal,
    )
      .then((result) => {
        setRankingResult(result)
        setRankingFailure(null)
      })
      .catch((error: unknown) => {
        if (isAbortError(error)) return
        setRankingFailure({
          key: rankingRequestKey,
          message: error instanceof Error ? error.message : 'Không tải được xếp hạng.',
        })
      })
      .finally(() => {
        if (!controller.signal.aborted) setCompletedRankingKey(rankingRequestKey)
      })

    return () => controller.abort()
  }, [
    boundaryCode,
    effectiveIndicatorCode,
    effectiveYear,
    offset,
    order,
    rankingRequestKey,
  ])

  const selectedFeature = useMemo(
    () =>
      mapResult?.layer.features.find(
        (feature) => feature.properties.area_id === selectedAreaID,
      ) ?? null,
    [mapResult, selectedAreaID],
  )

  function changeIndicator(nextCode: string) {
    setIndicatorCode(nextCode)
    setOffset(0)
    setSelectedAreaID(focusedAreaID)
  }

  function changeYear(nextYear: number) {
    setYear(nextYear)
    setOffset(0)
    setSelectedAreaID(focusedAreaID)
  }

  if (indicators.length === 0 || years.length === 0) {
    return (
      <section className="market-comparison-section" aria-labelledby="market-comparison-title">
        <div className="market-kpi-empty">
          <span aria-hidden="true">◫</span>
          <div>
            <h3 id="market-comparison-title">Chưa thể so sánh thị trường</h3>
            <p>Cần ít nhất một chỉ tiêu tổng hợp và một năm có dữ liệu.</p>
          </div>
        </div>
      </section>
    )
  }

  return (
    <section className="market-comparison-section" aria-labelledby="market-comparison-title">
      <div className="market-comparison-heading">
        <div>
          <span className="eyebrow">So sánh giữa các địa phương</span>
          <h2 id="market-comparison-title">Bản đồ và xếp hạng thị trường</h2>
          <p>
            So sánh trên cùng phiên bản địa giới; vùng màu xám chưa có số liệu tổng hợp.
          </p>
        </div>
        <span className="market-comparison-boundary">
          {mapResult?.boundary_set.name ?? boundaryCode}
        </span>
      </div>

      <div className="market-comparison-controls">
        <label>
          <span>Chỉ tiêu</span>
          <select
            value={effectiveIndicatorCode}
            onChange={(event) => changeIndicator(event.target.value)}
          >
            {indicators.map((indicator) => (
              <option key={indicator.code} value={indicator.code}>
                {indicator.name}
              </option>
            ))}
          </select>
        </label>

        <label>
          <span>Năm</span>
          <select
            value={effectiveYear}
            onChange={(event) => changeYear(Number(event.target.value))}
          >
            {[...years].reverse().map((availableYear) => (
              <option key={availableYear} value={availableYear}>
                {availableYear}
              </option>
            ))}
          </select>
        </label>

        <label>
          <span>Xếp hạng</span>
          <select
            value={order}
            onChange={(event) => {
              setOrder(event.target.value as 'asc' | 'desc')
              setOffset(0)
            }}
          >
            <option value="desc">Cao nhất trước</option>
            <option value="asc">Thấp nhất trước</option>
          </select>
        </label>
      </div>

      {mapResult && (
        <div className="market-comparison-stats" aria-label="Độ phủ dữ liệu bản đồ">
          <article>
            <span>Địa phương</span>
            <strong>{mapResult.statistics.area_count}</strong>
          </article>
          <article>
            <span>Có dữ liệu</span>
            <strong>{mapResult.statistics.data_count}</strong>
          </article>
          <article>
            <span>Thiếu dữ liệu</span>
            <strong>{mapResult.statistics.no_data_count}</strong>
          </article>
          <article>
            <span>Khoảng giá trị</span>
            <strong>
              {mapResult.statistics.min === null || mapResult.statistics.max === null
                ? '—'
                : `${compactFormatter.format(mapResult.statistics.min)}–${compactFormatter.format(mapResult.statistics.max)}`}
            </strong>
          </article>
        </div>
      )}

      {accessToken && !mapError && <MapSearchControl map={readyMap} areaID={0} boundaryCode={boundaryCode} />}
      <div className="market-comparison-workspace">
        <div className={`market-choropleth-panel ${mapLoading ? 'is-loading' : ''}`}>
          {mapError && <div className="market-comparison-error" role="alert">{mapError}</div>}
          {!mapError && !accessToken && (
            <div className="map-unavailable">
              Thiếu WEMAP_ACCESS_TOKEN nên chưa thể hiển thị bản đồ so sánh.
            </div>
          )}
          {!mapError && accessToken && (
            <MarketChoroplethMap
              accessToken={accessToken}
              result={mapResult}
              selectedAreaID={selectedAreaID}
              onSelectArea={setSelectedAreaID}
              onMapReady={setReadyMap}
            />
          )}

          {mapLoading && <span className="market-map-loading">Đang cập nhật lớp dữ liệu…</span>}

          {mapResult && (
            <div className="market-map-legend" aria-label="Chú giải màu bản đồ">
              <div className="market-map-legend-scale">
                {CHOROPLETH_COLORS.map((color) => (
                  <i key={color} style={{ backgroundColor: color }} />
                ))}
              </div>
              <div className="market-map-legend-labels">
                <span>{mapResult.statistics.min === null ? 'Thấp' : compactFormatter.format(mapResult.statistics.min)}</span>
                <span>{mapResult.statistics.max === null ? 'Cao' : compactFormatter.format(mapResult.statistics.max)}</span>
              </div>
              <span className="market-map-no-data"><i /> Không có dữ liệu</span>
            </div>
          )}

          {selectedFeature && (
            <div className="market-map-selection" aria-live="polite">
              <span>{selectedFeature.properties.code}</span>
              <strong>{selectedFeature.properties.full_name}</strong>
              <p>
                {selectedFeature.properties.value === null
                  ? 'Chưa có dữ liệu cho lát cắt đang chọn'
                  : `${valueFormatter.format(selectedFeature.properties.value)} ${selectedFeature.properties.unit}`}
              </p>
              {selectedFeature.properties.source && (
                <small>
                  {originLabel(selectedFeature.properties.source.data_origin)} ·{' '}
                  {selectedFeature.properties.source.name}
                </small>
              )}
            </div>
          )}
        </div>

        <aside className="market-ranking-panel" aria-busy={rankingLoading}>
          <div className="market-ranking-heading">
            <div>
              <span className="eyebrow">Bảng xếp hạng</span>
              <h3>{rankingResult?.indicator.name ?? 'Đang tải chỉ tiêu'}</h3>
            </div>
            <span>{rankingResult?.pagination.total ?? 0} địa phương có dữ liệu</span>
          </div>

          {rankingError ? (
            <div className="market-comparison-error" role="alert">{rankingError}</div>
          ) : rankingResult?.items.length ? (
            <ol className={`market-ranking-list ${rankingLoading ? 'is-loading' : ''}`}>
              {rankingResult.items.map((item) => (
                <li key={item.area.id} className={item.area.id === focusedAreaID ? 'is-current' : ''}>
                  <button type="button" onClick={() => setSelectedAreaID(item.area.id)}>
                    <span className="market-ranking-position">#{item.rank}</span>
                    <span className="market-ranking-name">
                      <strong>{item.area.name}</strong>
                      <small>
                        {item.area.id === focusedAreaID
                          ? `${focusedAreaName} · đang xem`
                          : originLabel(item.source.data_origin)}
                      </small>
                    </span>
                    <span className="market-ranking-value">
                      <strong>{valueFormatter.format(item.value)}</strong>
                      <small>{item.unit}</small>
                    </span>
                  </button>
                </li>
              ))}
            </ol>
          ) : (
            <div className="market-ranking-empty">
              {rankingLoading ? 'Đang tải xếp hạng…' : 'Không có dữ liệu để xếp hạng.'}
            </div>
          )}

          {rankingResult && rankingResult.pagination.total > 0 && (
            <div className="market-ranking-pagination">
              <button
                type="button"
                disabled={offset === 0 || rankingLoading}
                onClick={() => setOffset(Math.max(0, offset - RANKING_PAGE_SIZE))}
              >
                ← Trước
              </button>
              <span>
                {offset + 1}–{Math.min(offset + RANKING_PAGE_SIZE, rankingResult.pagination.total)}
                {' / '}{rankingResult.pagination.total}
              </span>
              <button
                type="button"
                disabled={!rankingResult.pagination.has_more || rankingLoading}
                onClick={() => setOffset(offset + RANKING_PAGE_SIZE)}
              >
                Sau →
              </button>
            </div>
          )}
        </aside>
      </div>

      <p className="market-comparison-note">
        Thứ hạng chỉ so sánh các địa phương có dữ liệu tổng hợp; các giá trị bằng nhau dùng cùng thứ hạng.
      </p>
    </section>
  )
}

