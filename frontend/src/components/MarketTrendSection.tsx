import { useEffect, useMemo, useState } from 'react'

import {
  getMarketIndicatorDefinition,
  getMarketIndicatorSeries,
} from '../api/marketApi'
import type {
  IndicatorSource,
  IndicatorDefinition,
  IndicatorDimensions,
  IndicatorSeries,
  IndicatorSeriesResult,
  MarketIndicatorSummary,
} from '../types/market'
import { preferredMarketIndicatorCode } from '../utils/marketIndicatorSelection'

interface MarketTrendSectionProps {
  areaID: number
  areaName: string
  indicators: MarketIndicatorSummary[]
  years: number[]
}

const chartColors = ['#17613e', '#2563eb', '#db6b18', '#9333ea', '#be123c']

const valueFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

const compactValueFormatter = new Intl.NumberFormat('vi-VN', {
  notation: 'compact',
  maximumFractionDigits: 1,
})

const technicalDimensionKeys = new Set([
  'statistic',
  'source_file',
  'valid_area_m2',
  'coverage_ratio',
  'boundary_set_code',
  'spatial_resolution',
  'valid_pixel_equivalent',
  'dataset_id',
  'source_database',
  'source_table',
])

const dimensionKeyLabels: Record<string, string> = {
  category: 'Nhóm',
  gender: 'Giới tính',
  industry: 'Ngành',
  sector: 'Ngành',
  sex: 'Giới tính',
  type: 'Loại',
  urban_rural: 'Khu vực',
}

function dimensionLabels(dimensions: IndicatorDimensions): string[] {
  if (!dimensions) return []

  return Object.entries(dimensions).flatMap(([key, rawValue]) => {
    if (technicalDimensionKeys.has(key)) return []
    if (rawValue === null || rawValue === undefined) return []

    const keyLabel = dimensionKeyLabels[key] ?? key.replaceAll('_', ' ')

    if (typeof rawValue === 'object' && !Array.isArray(rawValue)) {
      const label = (rawValue as Record<string, unknown>).label
      if (typeof label === 'string' && label.trim()) {
        return [`${keyLabel}: ${label}`]
      }
    }

    if (
      typeof rawValue === 'string' ||
      typeof rawValue === 'number' ||
      typeof rawValue === 'boolean'
    ) {
      return [`${keyLabel}: ${String(rawValue)}`]
    }

    return []
  })
}

function seriesName(series: IndicatorSeries, index: number): string {
  const labels = dimensionLabels(series.dimensions)
  if (labels.length > 0) return labels.slice(0, 2).join(' · ')

  const sourceFile = series.dimensions?.source_file
  if (typeof sourceFile === 'string') {
    const sourceYear = sourceFile.match(/(?:19|20)\d{2}/)?.[0]
    if (sourceYear) return sourceYear
  }

  if (series.points.length === 1) return String(series.points[0].year)
  return `Chuỗi ${index + 1}`
}

function sourceOriginLabel(origin: IndicatorSource['data_origin']): string {
  switch (origin) {
    case 'harmonized': return 'quy đổi địa giới'
    case 'derived_metric': return 'chỉ tiêu hệ thống tính'
    case 'derived_score': return 'điểm hỗ trợ quyết định'
    default: return 'công bố trực tiếp'
  }
}

function LineChart({ series }: { series: IndicatorSeries[] }) {
  const points = series.flatMap((item) => item.points)
  if (points.length === 0) return null

  const width = 900
  const height = 360
  const margin = { top: 24, right: 26, bottom: 48, left: 82 }
  const plotWidth = width - margin.left - margin.right
  const plotHeight = height - margin.top - margin.bottom
  const allYears = points.map((point) => point.year)
  const allValues = points.map((point) => point.value)
  const minYear = Math.min(...allYears)
  const maxYear = Math.max(...allYears)
  const rawMinValue = Math.min(...allValues)
  const rawMaxValue = Math.max(...allValues)
  const rawRange = rawMaxValue - rawMinValue
  const padding = rawRange === 0 ? Math.max(Math.abs(rawMaxValue) * 0.08, 1) : rawRange * 0.1
  const minValue = rawMinValue - padding
  const maxValue = rawMaxValue + padding
  const valueRange = maxValue - minValue
  const uniqueYears = [...new Set(allYears)].sort((left, right) => left - right)
  const yearStep = Math.max(1, Math.ceil(uniqueYears.length / 7))
  const displayedYears = uniqueYears.filter(
    (_, index) => index % yearStep === 0 || index === uniqueYears.length - 1,
  )
  const yTicks = Array.from({ length: 5 }, (_, index) => {
    return minValue + (valueRange * index) / 4
  })

  function xPosition(year: number): number {
    if (maxYear === minYear) return margin.left + plotWidth / 2
    return margin.left + ((year - minYear) / (maxYear - minYear)) * plotWidth
  }

  function yPosition(value: number): number {
    return margin.top + ((maxValue - value) / valueRange) * plotHeight
  }

  return (
    <div className="market-line-chart-scroll">
      <svg
        className="market-line-chart"
        viewBox={`0 0 ${width} ${height}`}
        role="img"
        aria-label="Biểu đồ chuỗi thời gian của chỉ tiêu đã chọn"
      >
        {yTicks.map((tick) => {
          const y = yPosition(tick)
          return (
            <g key={tick}>
              <line
                x1={margin.left}
                x2={width - margin.right}
                y1={y}
                y2={y}
                className="market-chart-grid-line"
              />
              <text
                x={margin.left - 12}
                y={y + 4}
                className="market-chart-axis-label"
                textAnchor="end"
              >
                {compactValueFormatter.format(tick)}
              </text>
            </g>
          )
        })}

        {displayedYears.map((year) => (
          <text
            key={year}
            x={xPosition(year)}
            y={height - 16}
            className="market-chart-axis-label"
            textAnchor="middle"
          >
            {year}
          </text>
        ))}

        {series.map((item, seriesIndex) => {
          const color = chartColors[seriesIndex % chartColors.length]
          const polylinePoints = item.points
            .map((point) => `${xPosition(point.year)},${yPosition(point.value)}`)
            .join(' ')

          return (
            <g key={`${JSON.stringify(item.dimensions)}-${item.unit}`}>
              <polyline
                points={polylinePoints}
                fill="none"
                stroke={color}
                strokeWidth="3"
                strokeLinejoin="round"
                strokeLinecap="round"
              />
              {item.points.map((point) => (
                <circle
                  key={`${point.year}-${point.value}`}
                  cx={xPosition(point.year)}
                  cy={yPosition(point.value)}
                  r="4.5"
                  fill="#fff"
                  stroke={color}
                  strokeWidth="3"
                >
                  <title>
                    {`${point.year}: ${valueFormatter.format(point.value)} ${item.unit} · ${point.source.name} · ${sourceOriginLabel(point.source.data_origin)}`}
                  </title>
                </circle>
              ))}
            </g>
          )
        })}
      </svg>
    </div>
  )
}

export function MarketTrendSection({
  areaID,
  areaName,
  indicators,
  years,
}: MarketTrendSectionProps) {
  const domains = useMemo(
    () => [...new Set(indicators.map((indicator) => indicator.domain))].sort(),
    [indicators],
  )
  const latestYear = years[years.length - 1] ?? 0
  const earliestVisibleYear = years[Math.max(0, years.length - 10)] ?? latestYear
  const initialIndicatorCode = preferredMarketIndicatorCode(indicators)
  const [selectedDomain, setSelectedDomain] = useState('')
  const [selectedIndicatorCode, setSelectedIndicatorCode] = useState(
    initialIndicatorCode,
  )
  const [fromYear, setFromYear] = useState(earliestVisibleYear)
  const [toYear, setToYear] = useState(latestYear)
  const [seriesResult, setSeriesResult] = useState<IndicatorSeriesResult | null>(
    null,
  )
  const [definition, setDefinition] = useState<IndicatorDefinition | null>(null)
  const [loading, setLoading] = useState(
    Boolean(initialIndicatorCode && earliestVisibleYear && latestYear),
  )
  const [error, setError] = useState<string | null>(null)

  const filteredIndicators = useMemo(
    () =>
      selectedDomain
        ? indicators.filter((indicator) => indicator.domain === selectedDomain)
        : indicators,
    [indicators, selectedDomain],
  )

  useEffect(() => {
    if (!selectedIndicatorCode || !fromYear || !toYear) return

    const controller = new AbortController()

    Promise.all([
      getMarketIndicatorSeries(
        areaID,
        selectedIndicatorCode,
        fromYear,
        toYear,
        controller.signal,
      ),
      getMarketIndicatorDefinition(selectedIndicatorCode, controller.signal),
    ])
      .then(([nextSeries, nextDefinition]) => {
        setSeriesResult(nextSeries)
        setDefinition(nextDefinition)
      })
      .catch((requestError: unknown) => {
        if (controller.signal.aborted) return
        setError(
          requestError instanceof Error
            ? requestError.message
            : 'Không thể tải chuỗi thời gian.',
        )
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })

    return () => controller.abort()
  }, [areaID, fromYear, selectedIndicatorCode, toYear])

  function handleDomainChange(domain: string) {
    setSelectedDomain(domain)
    const nextIndicators = domain
      ? indicators.filter((indicator) => indicator.domain === domain)
      : indicators

    if (!nextIndicators.some((indicator) => indicator.code === selectedIndicatorCode)) {
      setLoading(true)
      setError(null)
      setSelectedIndicatorCode(preferredMarketIndicatorCode(nextIndicators))
    }
  }

  if (years.length === 0 || indicators.length === 0) {
    return (
      <section className="market-trend-section" aria-labelledby="market-trend-title">
        <div className="market-trend-heading">
          <div>
            <span className="eyebrow">Phân tích nhiều năm</span>
            <h2 id="market-trend-title">Xu hướng chỉ tiêu</h2>
          </div>
        </div>
        <div className="market-kpi-empty">
          <span aria-hidden="true">⌁</span>
          <div>
            <h3>Chưa có chuỗi thời gian để phân tích</h3>
            <p>Chỉ tiêu sẽ xuất hiện khi địa phương có dữ liệu Gold hợp lệ.</p>
          </div>
        </div>
      </section>
    )
  }

  return (
    <section
      className="market-trend-section"
      aria-labelledby="market-trend-title"
      aria-busy={loading}
    >
      <div className="market-trend-heading">
        <div>
          <span className="eyebrow">Phân tích nhiều năm</span>
          <h2 id="market-trend-title">Xu hướng chỉ tiêu</h2>
          <p>
            Theo dõi biến động tại {areaName}; mỗi đường biểu diễn một nhóm chiều dữ liệu.
          </p>
        </div>
      </div>

      <div className="market-trend-controls">
        <label>
          <span>Lĩnh vực</span>
          <select
            value={selectedDomain}
            onChange={(event) => handleDomainChange(event.target.value)}
          >
            <option value="">Tất cả lĩnh vực</option>
            {domains.map((domain) => (
              <option key={domain} value={domain}>
                {domain}
              </option>
            ))}
          </select>
        </label>

        <label className="market-trend-indicator-control">
          <span>Chỉ tiêu</span>
          <select
            value={selectedIndicatorCode}
            onChange={(event) => {
              setLoading(true)
              setError(null)
              setSelectedIndicatorCode(event.target.value)
            }}
          >
            {filteredIndicators.map((indicator) => (
              <option key={indicator.code} value={indicator.code}>
                {indicator.name}
              </option>
            ))}
          </select>
        </label>

        <label>
          <span>Từ năm</span>
          <select
            value={fromYear}
            onChange={(event) => {
              const nextYear = Number(event.target.value)
              setLoading(true)
              setError(null)
              setFromYear(nextYear)
              if (nextYear > toYear) setToYear(nextYear)
            }}
          >
            {years.map((year) => (
              <option key={year} value={year}>
                {year}
              </option>
            ))}
          </select>
        </label>

        <label>
          <span>Đến năm</span>
          <select
            value={toYear}
            onChange={(event) => {
              const nextYear = Number(event.target.value)
              setLoading(true)
              setError(null)
              setToYear(nextYear)
              if (nextYear < fromYear) setFromYear(nextYear)
            }}
          >
            {years.map((year) => (
              <option key={year} value={year}>
                {year}
              </option>
            ))}
          </select>
        </label>
      </div>

      {error ? (
        <div className="market-trend-message market-trend-error" role="alert">
          {error}
        </div>
      ) : loading && seriesResult === null ? (
        <div className="market-trend-message">Đang tải chuỗi thời gian…</div>
      ) : seriesResult ? (
        <div className={loading ? 'market-trend-content is-refreshing' : 'market-trend-content'}>
          <div className="market-chart-panel">
            <div className="market-chart-summary">
              <div>
                <strong>{seriesResult.indicator.name}</strong>
                <span>
                  {seriesResult.from_year}–{seriesResult.to_year}
                </span>
              </div>
              <div className="market-chart-legend">
                {seriesResult.series.map((item, index) => {
                  const label = seriesName(item, index)
                  return (
                    <span
                      key={`${JSON.stringify(item.dimensions)}-${item.unit}`}
                      title={label}
                    >
                      <i
                        style={{
                          backgroundColor:
                            chartColors[index % chartColors.length],
                        }}
                      />
                      {label}
                    </span>
                  )
                })}
              </div>
            </div>
            {seriesResult.series.length > 0 ? (
              <LineChart series={seriesResult.series} />
            ) : (
              <div className="market-trend-message market-chart-empty">
                Không có dữ liệu cho chỉ tiêu trong khoảng năm đã chọn.
              </div>
            )}
          </div>

          {definition && (
            <aside className="market-indicator-definition">
              <span className="eyebrow">Định nghĩa chỉ tiêu</span>
              <h3>{definition.name}</h3>
              <p>{definition.description || 'Chưa có mô tả phương pháp tính.'}</p>
              <dl>
                <div>
                  <dt>Đơn vị chuẩn</dt>
                  <dd>{definition.default_unit || 'Chưa xác định'}</dd>
                </div>
                <div>
                  <dt>Ý nghĩa chiều tăng</dt>
                  <dd>
                    {definition.higher_is_better === null
                      ? 'Chưa kết luận'
                      : definition.higher_is_better
                        ? 'Giá trị cao thường tích cực'
                        : 'Giá trị thấp thường tích cực'}
                  </dd>
                </div>
              </dl>

              {definition.aggregation && (
                <div className="market-definition-aggregation">
                  <strong>Quy tắc gộp địa giới</strong>
                  <span>
                    {definition.aggregation.method} · phiên bản{' '}
                    {definition.aggregation.rule_version}
                  </span>
                  {definition.aggregation.unsupported_reason && (
                    <small>{definition.aggregation.unsupported_reason}</small>
                  )}
                  {definition.aggregation.methodology_url && (
                    <a
                      href={definition.aggregation.methodology_url}
                      target="_blank"
                      rel="noreferrer"
                    >
                      Xem phương pháp ↗
                    </a>
                  )}
                </div>
              )}

              <div className="market-definition-sources">
                <strong>Nguồn công bố</strong>
                {definition.sources.map((source) => (
                  <article key={source.dataset_id}>
                    <span>{source.name}</span>
                    <small>{source.dataset_title}</small>
                    <small>
                      {source.source_database} · {source.source_table}
                    </small>
                    {source.base_url && (
                      <a href={source.base_url} target="_blank" rel="noreferrer">
                        Mở nguồn ↗
                      </a>
                    )}
                  </article>
                ))}
              </div>
            </aside>
          )}
        </div>
      ) : (
        <div className="market-trend-message">Chọn một chỉ tiêu để bắt đầu.</div>
      )}
    </section>
  )
}
