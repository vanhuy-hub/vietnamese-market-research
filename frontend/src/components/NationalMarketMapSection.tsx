/**
 * Bản đồ Việt Nam trên trang chủ, dùng API map-layer để luôn có polygon của
 * toàn bộ boundary set kể cả khi một tỉnh chưa có số liệu chỉ tiêu.
 */
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'

import { getMarketMapLayer } from '../api/marketApi'
import type {
  MarketIndicatorSummary,
  MarketMapLayerResult,
} from '../types/market'
import { provincePath } from '../utils/geographyPath'
import { preferredMarketIndicatorCode } from '../utils/marketIndicatorSelection'
import { MarketChoroplethMap } from './MarketChoroplethMap'

interface NationalMarketMapSectionProps {
  accessToken: string
  boundaryCode: string
  indicators: MarketIndicatorSummary[]
  years: number[]
  selectedAreaID: number | null
  onSelectArea: (areaID: number, areaName: string) => void
}

const valueFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError'
}

export function NationalMarketMapSection({
  accessToken,
  boundaryCode,
  indicators,
  years,
  selectedAreaID,
  onSelectArea,
}: NationalMarketMapSectionProps) {
  const preferredIndicatorCode = preferredMarketIndicatorCode(indicators)
  const [indicatorCode, setIndicatorCode] = useState(preferredIndicatorCode)
  const [year, setYear] = useState(years.at(-1) ?? 0)
  const effectiveIndicatorCode = indicators.some(
    (indicator) => indicator.code === indicatorCode,
  )
    ? indicatorCode
    : preferredIndicatorCode
  const effectiveYear = years.includes(year) ? year : years.at(-1) ?? 0
  const requestKey = `${boundaryCode}:${effectiveIndicatorCode}:${effectiveYear}`
  const [resultState, setResultState] = useState<{
    key: string
    result: MarketMapLayerResult
  } | null>(null)
  const [completedKey, setCompletedKey] = useState('')
  const [failure, setFailure] = useState<{
    key: string
    message: string
  } | null>(null)
  const result = resultState?.key === requestKey ? resultState.result : null
  const error = failure?.key === requestKey ? failure.message : null
  const loading = Boolean(effectiveIndicatorCode && effectiveYear) &&
    completedKey !== requestKey

  useEffect(() => {
    if (!effectiveIndicatorCode || !effectiveYear || !boundaryCode) return

    const controller = new AbortController()

    void getMarketMapLayer(
      effectiveIndicatorCode,
      effectiveYear,
      boundaryCode,
      controller.signal,
    )
      .then((nextResult) => {
        setResultState({ key: requestKey, result: nextResult })
        setFailure(null)
      })
      .catch((requestError: unknown) => {
        if (isAbortError(requestError)) return
        setFailure({
          key: requestKey,
          message:
            requestError instanceof Error
              ? requestError.message
              : 'Không tải được bản đồ thị trường Việt Nam.',
        })
      })
      .finally(() => {
        if (!controller.signal.aborted) setCompletedKey(requestKey)
      })

    return () => controller.abort()
  }, [
    boundaryCode,
    effectiveIndicatorCode,
    effectiveYear,
    requestKey,
  ])

  const selectedFeature = useMemo(
    () =>
      result?.layer.features.find(
        (feature) => feature.properties.area_id === selectedAreaID,
      ) ?? null,
    [result, selectedAreaID],
  )

  if (indicators.length === 0 || years.length === 0) {
    return (
      <section className="home-map-section" aria-labelledby="home-map-title">
        <div className="home-map-empty">
          <h2 id="home-map-title">Bản đồ thị trường Việt Nam</h2>
          <p>Chưa có lát cắt chỉ tiêu và năm dữ liệu để dựng bản đồ.</p>
        </div>
      </section>
    )
  }

  function selectArea(areaID: number) {
    const feature = result?.layer.features.find(
      (item) => item.properties.area_id === areaID,
    )
    if (feature) onSelectArea(areaID, feature.properties.full_name)
  }

  return (
    <section className="home-map-section" aria-labelledby="home-map-title">
      <div className="home-map-heading">
        <div>
          <span className="eyebrow">Toàn cảnh quốc gia</span>
          <h2 id="home-map-title">Bản đồ thị trường Việt Nam</h2>
          <p>
            Chọn một tỉnh trên bản đồ để xem vị thế nổi bật và mở hồ sơ thị
            trường chi tiết.
          </p>
        </div>
        <span>{result?.boundary_set.name ?? boundaryCode}</span>
      </div>

      <div className="home-map-controls">
        <label>
          <span>Chỉ tiêu tô màu</span>
          <select
            value={effectiveIndicatorCode}
            onChange={(event) => setIndicatorCode(event.target.value)}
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
            onChange={(event) => setYear(Number(event.target.value))}
          >
            {[...years].reverse().map((availableYear) => (
              <option key={availableYear} value={availableYear}>
                {availableYear}
              </option>
            ))}
          </select>
        </label>
        {result && (
          <div className="home-map-coverage">
            <strong>{result.statistics.data_count}</strong>
            <span>/{result.statistics.area_count} địa phương có dữ liệu</span>
          </div>
        )}
      </div>

      <div className="home-map-workspace">
        <div className={`home-map-canvas ${loading ? 'is-loading' : ''}`}>
          {error ? (
            <div className="home-map-empty is-error" role="alert">
              {error}
            </div>
          ) : accessToken ? (
            <MarketChoroplethMap
              accessToken={accessToken}
              result={result}
              selectedAreaID={selectedAreaID}
              onSelectArea={selectArea}
            />
          ) : (
            <div className="home-map-empty">
              Thiếu WEMAP_ACCESS_TOKEN nên chưa thể hiển thị bản đồ.
            </div>
          )}
          {loading && <span className="home-map-loading">Đang cập nhật dữ liệu…</span>}
        </div>

        <aside className="home-map-detail">
          {selectedFeature ? (
            <>
              <span className="eyebrow">Địa phương đang chọn</span>
              <h3>{selectedFeature.properties.full_name}</h3>
              <dl>
                <div>
                  <dt>Mã địa phương</dt>
                  <dd>{selectedFeature.properties.code}</dd>
                </div>
                <div>
                  <dt>{result?.indicator.name}</dt>
                  <dd>
                    {selectedFeature.properties.value === null
                      ? 'Chưa có dữ liệu'
                      : `${valueFormatter.format(selectedFeature.properties.value)} ${selectedFeature.properties.unit}`}
                  </dd>
                </div>
                <div>
                  <dt>Nguồn</dt>
                  <dd>
                    {selectedFeature.properties.source?.name ?? 'Đang cập nhật'}
                  </dd>
                </div>
              </dl>
              <Link
                className="primary-button"
                to={provincePath(
                  selectedFeature.properties.code,
                  selectedFeature.properties.name,
                )}
              >
                Mở hồ sơ địa phương
              </Link>
            </>
          ) : (
            <div className="home-map-detail-placeholder">
              Chọn một địa phương trên bản đồ để xem thông tin.
            </div>
          )}
        </aside>
      </div>
    </section>
  )
}
