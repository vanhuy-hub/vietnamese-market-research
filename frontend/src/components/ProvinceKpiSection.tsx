/**
 * Khối KPI trên hồ sơ tỉnh/thành phố.
 *
 * Component chỉ trình bày dữ liệu đã tải bởi route loader. Khi đổi năm, query
 * parameter được cập nhật để React Router chạy lại loader và URL vẫn chia sẻ
 * được. Màu trend chỉ biểu diễn hướng tăng/giảm, không kết luận tốt/xấu.
 */
import { useEffect, useMemo, useState } from 'react'
import { useNavigation, useSearchParams } from 'react-router'

import { getMarketAreaHighlights } from '../api/marketApi'
import type {
  AreaIndicatorItem,
  AreaIndicatorOverview,
  IndicatorSource,
  MarketHighlight,
  MarketHighlightsResult,
} from '../types/market'
import { groupMarketIndicators } from '../utils/marketIndicatorGroups'
import type { MarketIndicatorGroupKey } from '../utils/marketIndicatorGroups'
import { IndicatorIcon } from './IndicatorIcon'

interface ProvinceKpiSectionProps {
  overview: AreaIndicatorOverview | null
  years: number[]
  areaName: string
  areaID: number
  groups?: readonly MarketIndicatorGroupKey[]
}

const valueFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

const percentFormatter = new Intl.NumberFormat('vi-VN', {
  minimumFractionDigits: 1,
  maximumFractionDigits: 2,
})

const domainLabels: Record<string, string> = {
  population_labor: 'Dân số & lao động',
  population: 'Dân số',
  enterprise: 'Doanh nghiệp',
  industry: 'Công nghiệp',
  education: 'Giáo dục',
  economy: 'Kinh tế',
  trade: 'Thương mại',
  investment_construction: 'Đầu tư & xây dựng',
  transport_logistics: 'Logistics & vận tải',
  tourism: 'Du lịch',
  climate: 'Khí hậu',
  soil: 'Tài nguyên đất',
  decision_support: 'Hỗ trợ quyết định',
}

function signedValue(value: number): string {
  const prefix = value > 0 ? '+' : ''
  return `${prefix}${valueFormatter.format(value)}`
}

function trendClass(indicator: AreaIndicatorItem): string {
  if (indicator.absolute_change === null) {
    return 'kpi-trend-missing'
  }
  if (indicator.absolute_change > 0) {
    return 'kpi-trend-up'
  }
  if (indicator.absolute_change < 0) {
    return 'kpi-trend-down'
  }
  return 'kpi-trend-flat'
}

function trendSymbol(indicator: AreaIndicatorItem): string {
  if (indicator.absolute_change === null) return '—'
  if (indicator.absolute_change > 0) return '↗'
  if (indicator.absolute_change < 0) return '↘'
  return '→'
}

function sourceOriginLabel(source: IndicatorSource): string {
  switch (source.data_origin) {
    case 'harmonized':
      return 'Đã quy đổi địa giới'
    case 'derived_metric':
      return 'Chỉ tiêu hệ thống tính'
    case 'derived_score':
      return 'Điểm hỗ trợ quyết định'
    default:
      return 'Công bố trực tiếp'
  }
}

function isAbortError(error: unknown): boolean {
  return error instanceof DOMException && error.name === 'AbortError'
}

function KpiCard({
  indicator,
  highlight,
}: {
  indicator: AreaIndicatorItem
  highlight?: MarketHighlight
}) {
  const isIncome = indicator.code === 'income_per_capita_annual'
  const domainLabel = isIncome ? 'Thu nhập dân cư' : domainLabels[indicator.domain] ?? indicator.domain
  const officialIncome = isIncome && indicator.year === 2026 && indicator.source.table === 'ward_income_6019_2026'
  const sourceName = officialIncome
    ? 'UBND thành phố Đà Nẵng · QĐ 6019/QĐ-UBND ngày 23/12/2026'
    : indicator.source.name.trim() || 'Nguồn đang cập nhật'
  const highlightDirection = highlight?.relative_position.direction
  const cardClassName = [
    'market-kpi-card',
    highlight ? 'market-kpi-card-highlighted' : '',
    highlightDirection === 'high' ? 'market-kpi-card-top' : '',
    highlightDirection === 'low' ? 'market-kpi-card-low' : '',
  ]
    .filter(Boolean)
    .join(' ')

  return (
    <article className={cardClassName}>
      <div className="market-kpi-card-topline">
        <span className="market-kpi-domain">
          <IndicatorIcon code={indicator.code} domain={indicator.domain} />
          {domainLabel}
        </span>
        <span className="market-kpi-year">{indicator.year}</span>
      </div>

      {highlight && (
        <div
          className={`market-kpi-rank-badge market-kpi-rank-${highlight.relative_position.direction}`}
        >
          <span aria-hidden="true">★</span>
          <strong>
            {highlight.relative_position.direction === 'high'
              ? 'Top cao'
              : 'Top thấp'}
          </strong>
          <span>
            Hạng {highlight.relative_position.rank}/
            {highlight.relative_position.compared_area_count}
          </span>
        </div>
      )}

      <div className="market-kpi-heading">
        <h3>{indicator.name}</h3>
        {officialIncome && <span className="market-kpi-year">Kết quả thực hiện năm 2026</span>}
        {indicator.description && <p>{indicator.description}</p>}
      </div>

      <div className="market-kpi-value-row">
        <strong title={valueFormatter.format(indicator.value)}>
          {valueFormatter.format(indicator.value)}
        </strong>
        <span>{indicator.unit}</span>
      </div>

      <div className={`market-kpi-trend ${trendClass(indicator)}`}>
        <span className="market-kpi-trend-icon" aria-hidden="true">
          {trendSymbol(indicator)}
        </span>

        {indicator.previous_value === null ? (
          <div>
            <strong>Chưa có dữ liệu so sánh</strong>
            <small>Không tìm thấy số liệu năm {indicator.year - 1}</small>
          </div>
        ) : (
          <div>
            <strong>
              {indicator.absolute_change === null
                ? 'Chưa tính được biến động'
                : `${signedValue(indicator.absolute_change)} ${indicator.unit}`}
              {indicator.percent_change !== null && (
                <span>
                  {' '}
                  ({indicator.percent_change > 0 ? '+' : ''}
                  {percentFormatter.format(indicator.percent_change)}%)
                </span>
              )}
            </strong>
            <small>
              So với {valueFormatter.format(indicator.previous_value)}{' '}
              {indicator.unit} năm {indicator.year - 1}
            </small>
          </div>
        )}
      </div>

      {highlight?.summary && (
        <p className="market-kpi-highlight-summary">{highlight.summary}</p>
      )}

      <footer className="market-kpi-source">
        <span
          className={`market-data-origin market-data-origin-${indicator.source.data_origin}`}
        >
          {sourceOriginLabel(indicator.source)}
        </span>
        <span>Nguồn: {sourceName}</span>
      </footer>
    </article>
  )
}

export function ProvinceKpiSection({
  overview,
  years,
  areaName,
  areaID,
  groups,
}: ProvinceKpiSectionProps) {
  const [searchParams, setSearchParams] = useSearchParams()
  const navigation = useNavigation()
  const isRefreshing = navigation.state !== 'idle'
  const yearOptions = [...years].reverse()
  const highlightRequestKey = overview?.area.admin_level === 1
    ? `${areaID}:${overview.year}`
    : ''
  const [highlightState, setHighlightState] = useState<{
    key: string
    result: MarketHighlightsResult
  } | null>(null)
  const [completedHighlightKey, setCompletedHighlightKey] = useState('')
  const highlightResult =
    highlightState?.key === highlightRequestKey
      ? highlightState.result
      : null
  const highlightsLoading = Boolean(highlightRequestKey) &&
    completedHighlightKey !== highlightRequestKey
  const highlightsByIndicator = useMemo(
    () =>
      new Map(
        (highlightResult?.highlights ?? []).map((highlight) => [
          highlight.indicator.code,
          highlight,
        ]),
      ),
    [highlightResult],
  )
  const groupedIndicators = useMemo(
    () => groupMarketIndicators(overview?.indicators ?? []).filter(group => !groups || groups.includes(group.key)),
    [overview, groups],
  )

  useEffect(() => {
    if (!overview || !highlightRequestKey) return

    const controller = new AbortController()

    void getMarketAreaHighlights(areaID, overview.year, controller.signal)
      .then((result) => {
        setHighlightState({ key: highlightRequestKey, result })
      })
      .catch((error: unknown) => {
        if (!isAbortError(error)) {
          setHighlightState(null)
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) {
          setCompletedHighlightKey(highlightRequestKey)
        }
      })

    return () => controller.abort()
  }, [areaID, highlightRequestKey, overview])

  function handleYearChange(year: string) {
    const nextParameters = new URLSearchParams(searchParams)
    nextParameters.set('year', year)
    setSearchParams(nextParameters)
  }

  if (overview === null) {
    return (
      <section className="market-kpi-section" aria-labelledby="market-kpi-title">
        <div className="market-kpi-section-header">
          <div>
            <span className="eyebrow">Sức khỏe thị trường</span>
            <h2 id="market-kpi-title">Chỉ số nổi bật</h2>
            <p>Dữ liệu thống kê cho {areaName} đang được cập nhật.</p>
          </div>
        </div>
        <div className="market-kpi-empty">
          <span aria-hidden="true">◇</span>
          <div>
            <h3>Chưa có năm dữ liệu khả dụng</h3>
            <p>Danh sách năm được lấy trực tiếp từ dữ liệu Gold của hệ thống.</p>
          </div>
        </div>
      </section>
    )
  }

  return (
    <section
      className="market-kpi-section"
      aria-labelledby="market-kpi-title"
      aria-busy={isRefreshing || highlightsLoading}
    >
      <div className="market-kpi-section-header">
        <div>
          <span className="eyebrow">Sức khỏe thị trường</span>
          <h2 id="market-kpi-title">Chỉ số nổi bật năm {overview.year}</h2>
          <p>
            Quy mô, biến động và thứ hạng tương đối của {overview.area.full_name}
            trong cùng phiên bản địa giới.
          </p>
        </div>

        <div className="market-kpi-controls">
          <span className="market-kpi-count">
            {groupedIndicators.reduce((sum, group) => sum + group.indicatorCount, 0)} chỉ tiêu
          </span>
          <label>
            <span>Năm thống kê</span>
            <select
              value={overview.year}
              onChange={(event) => handleYearChange(event.target.value)}
              disabled={isRefreshing}
            >
              {yearOptions.map((year) => (
                <option key={year} value={year}>
                  {year}
                </option>
              ))}
            </select>
          </label>
        </div>
      </div>

      {groupedIndicators.length === 0 ? (
        <div className="market-kpi-empty">
          <span aria-hidden="true">◇</span>
          <div>
            <h3>Chưa có số liệu thuộc nhóm này năm {overview.year}</h3>
            <p>Hãy chọn một năm khác hoặc quay lại sau khi dữ liệu được cập nhật.</p>
          </div>
        </div>
      ) : (
        <div className="market-kpi-groups">
          <nav className="market-kpi-group-nav" aria-label="Nhóm chỉ tiêu thị trường">
            {groupedIndicators.map((group) => (
              <a key={group.key} href={`#market-kpi-group-${group.key}`}>
                <span>{group.shortTitle}</span>
                <strong>{group.indicatorCount}</strong>
              </a>
            ))}
          </nav>

          {groupedIndicators.map((group, groupIndex) => (
            <section
              key={group.key}
              id={`market-kpi-group-${group.key}`}
              className={`market-kpi-group market-kpi-group-${group.key}`}
              aria-labelledby={`market-kpi-group-title-${group.key}`}
            >
              <header className="market-kpi-group-header">
                <span className="market-kpi-group-index" aria-hidden="true">
                  {String(groupIndex + 1).padStart(2, '0')}
                </span>
                <div>
                  <h3 id={`market-kpi-group-title-${group.key}`}>{group.title}</h3>
                  <p>{group.description}</p>
                </div>
                <span className="market-kpi-group-count">
                  {group.indicatorCount} chỉ tiêu
                </span>
              </header>

              <div className="market-kpi-subgroups">
                {group.subgroups.map((subgroup) => (
                  <section className="market-kpi-subgroup" key={subgroup.key}>
                    <header className="market-kpi-subgroup-header">
                      <span className="market-kpi-subgroup-icon">
                        <IndicatorIcon
                          code={subgroup.iconCode}
                          domain={subgroup.iconDomain}
                        />
                      </span>
                      <div>
                        <h4>{subgroup.title}</h4>
                        <p>{subgroup.description}</p>
                      </div>
                      <span>{subgroup.indicators.length}</span>
                    </header>

                    <div
                      className={`market-kpi-grid ${isRefreshing ? 'is-refreshing' : ''}`}
                    >
                      {subgroup.indicators.map((indicator) => (
                        <KpiCard
                          key={`${indicator.id}-${JSON.stringify(indicator.dimensions ?? {})}`}
                          indicator={indicator}
                          highlight={highlightsByIndicator.get(indicator.code)}
                        />
                      ))}
                    </div>
                  </section>
                ))}
              </div>
            </section>
          ))}
        </div>
      )}
    </section>
  )
}
