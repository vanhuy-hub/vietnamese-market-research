/** Choropleth chỉ tiêu cấp xã, dùng dữ liệu hồ sơ tỉnh (không gọi lại API). */
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import type wemapgl from 'wemap-gl-js'

import type { ProvinceDetail, WardBoundaryFeatureCollection, WardComparisonMetric, WardSummary } from '../types/geography'
import type { MarketMapLayerResult } from '../types/market'
import { wardPath } from '../utils/geographyPath'
import { useTemporalLink } from '../utils/temporalSelection'
import { MarketChoroplethMap } from './MarketChoroplethMap'
import { MapSearchControl } from './MapSearchControl'
import './ProvinceWardPopulationMap.css'

type Metric = 'population' | 'density' | 'area' | 'income'

const METRICS = {
  population: { label: 'Dân số', unit: 'người', snapshot: 'snapshot:danang_map_ward_population', annual: 'annual:population:' },
  density: { label: 'Mật độ dân số', unit: 'người/km²', snapshot: 'snapshot:danang_map_ward_population_density', annual: 'annual:population_density:' },
  area: { label: 'Diện tích', unit: 'km²', snapshot: '', annual: '' },
  income: { label: 'Thu nhập bình quân đầu người', unit: 'triệu đồng/người/năm', snapshot: '', annual: 'annual:income_per_capita_annual:' },
} as const
const METRIC_OPTIONS: Metric[] = ['population', 'density', 'area', 'income']
const AREA_METRIC_KEY = 'geometry:area'
const COLORS = ['#e8f5e9', '#b8dfc2', '#72bd8a', '#2f8f58', '#145c37']
const decimal = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 2 })
const integer = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 0 })

function valid(value: number | null | undefined): value is number {
  return typeof value === 'number' && Number.isFinite(value) && value >= 0
}
function groupKey(metric: WardComparisonMetric) {
  // Nguồn và kỳ riêng biệt; không trộn bản chụp với số liệu thống kê năm.
  return JSON.stringify([metric.metric_key, metric.period_key, metric.source_name, metric.unit])
}
function isMetric(metric: WardComparisonMetric, type: Metric) {
  const spec = METRICS[type]
  return metric.unit === spec.unit &&
    ((spec.snapshot !== '' && metric.metric_key === spec.snapshot) ||
     (spec.annual !== '' && metric.metric_key.startsWith(spec.annual)))
}

function metricValues(ward: WardSummary, metric: Metric): WardComparisonMetric[] {
  if (metric === 'area') {
    return [{
      metric_key: AREA_METRIC_KEY,
      metric_name: METRICS.area.label,
      unit: METRICS.area.unit,
      period_key: 'boundary',
      period_label: 'Theo bộ địa giới đang chọn',
      source_name: 'Dữ liệu địa giới GIS',
      value: valid(ward.area_km2) && ward.area_km2 > 0 ? ward.area_km2 : null,
    }]
  }
  return (ward.comparison_metrics ?? []).filter(item => isMetric(item, metric))
}

interface Props {
  province: ProvinceDetail
  wards: WardSummary[]
  boundaries: WardBoundaryFeatureCollection
  accessToken: string
}

export function ProvinceWardPopulationMap({ province, wards, boundaries, accessToken }: Props) {
  const temporalLink = useTemporalLink()
  const [metric, setMetric] = useState<Metric>('population')
  const [selectedID, setSelectedID] = useState<number | null>(null)
  const [readyMap, setReadyMap] = useState<InstanceType<typeof wemapgl.Map> | null>(null)
  const spec = METRICS[metric]
  const incomeMode = metric === 'income'
  const formatter = metric === 'population' ? integer : decimal

  const groups = useMemo(() => {
    const byKey = new Map<string, WardComparisonMetric>()
    for (const ward of wards) {
      for (const item of metricValues(ward, metric)) {
        byKey.set(groupKey(item), item)
      }
    }
    return [...byKey.entries()].sort((a,b) =>
      Number(b[1].metric_key.startsWith('snapshot:')) - Number(a[1].metric_key.startsWith('snapshot:'))
      || b[1].period_key.localeCompare(a[1].period_key, 'vi-VN', { numeric: true })
      || a[1].source_name.localeCompare(b[1].source_name, 'vi-VN'))
  }, [wards, metric])
  // UI only selects the indicator; choose one source/period group, never mix groups.
  const effectiveGroup = groups[0]
  const activeKey = effectiveGroup?.[0] ?? ''
  const selectedMetric = effectiveGroup?.[1]

  const rows = useMemo(() => {
    const geometries = new Map(boundaries.features.map(feature => [feature.id, feature.geometry]))
    return wards.map(ward => {
      const values = metricValues(ward, metric).filter(item => groupKey(item) === activeKey)
      return { ward, geometry: geometries.get(ward.id) ?? null,
        value: values.length === 1 && valid(values[0].value) ? values[0].value : null }
    })
  }, [wards, boundaries, activeKey, metric])

  const result = useMemo<Pick<MarketMapLayerResult, 'statistics' | 'layer'>>(() => {
    const values = rows.flatMap(row => row.geometry && row.value !== null ? [row.value] : [])
    const mapped = rows.filter(row => row.geometry !== null)
    return {
      statistics: {
        area_count: mapped.length, data_count: values.length, no_data_count: mapped.length - values.length,
        min: values.length ? Math.min(...values) : null,
        max: values.length ? Math.max(...values) : null,
      },
      layer: { type: 'FeatureCollection', features: mapped.map(({ward, geometry, value}) => ({
        type: 'Feature', id: ward.id, geometry,
        properties: { area_id: ward.id, code: ward.code, name: ward.name, full_name: ward.full_name,
          value, unit: spec.unit, has_data: value !== null },
      })) },
    }
  }, [rows, spec.unit])
  const rankedRows = useMemo(() => {
    const sorted = [...rows].sort((a, b) => {
      if (a.value === null || b.value === null) {
        if (a.value === null && b.value !== null) return 1
        if (a.value !== null && b.value === null) return -1
      } else if (a.value !== b.value) {
        return b.value - a.value
      }
      return a.ward.full_name.localeCompare(b.ward.full_name, 'vi-VN')
        || a.ward.code.localeCompare(b.ward.code, 'vi-VN', { numeric: true })
    })
    let rank = 0
    return sorted.map((row, index) => {
      if (row.value !== null && (index === 0 || row.value !== sorted[index - 1].value)) rank = index + 1
      return { ...row, rank: row.value === null ? null : rank }
    })
  }, [rows])
  const rankedCount = rankedRows.filter(row => row.rank !== null).length
  const selected = rankedRows.find(row => row.ward.id === selectedID)
  const noGeometryCount = rows.length - result.statistics.area_count

  function profileLink(ward: WardSummary) {
    return temporalLink(wardPath(province.code, province.name, ward.code, ward.name)
      + (incomeMode ? '?tab=kinh-te' + (selectedMetric ? '&year=' + encodeURIComponent(selectedMetric.period_key) : '') : ''))
  }

  const metricControl = (
    <label className="province-ward-demography-select">
          <span>Chỉ tiêu so sánh</span>
          <select value={metric} onChange={event => {
            const next = event.target.value as Metric
            if (METRIC_OPTIONS.includes(next)) setMetric(next)
          }}>
            {METRIC_OPTIONS.map(item => <option key={item} value={item}>{METRICS[item].label}</option>)}
          </select>
        </label>
  )

  return (
    <section className="market-comparison-section province-ward-demography" aria-labelledby="province-ward-comparison-title">
      <div className="market-comparison-heading">
        <div>
          <span className="eyebrow">So sánh nội tỉnh</span>
          <h2 id="province-ward-comparison-title">Bản đồ so sánh xã, phường</h2>
          <p>So sánh giữa các đơn vị trực thuộc {province.full_name}, trong cùng bộ địa giới.</p>
        </div>
        <span className="market-comparison-boundary">{province.boundary_name}</span>
      </div>
      <div className="market-comparison-stats">
        <article><span>Đơn vị cấp xã</span><strong>{integer.format(rows.length)}</strong></article>
        <article><span>Có dữ liệu trên bản đồ</span><strong>{integer.format(result.statistics.data_count)}</strong></article>
        <article><span>Chưa có số liệu trên bản đồ</span><strong>{integer.format(result.statistics.no_data_count)}</strong></article>
        <article><span>Chưa có ranh giới</span><strong>{integer.format(noGeometryCount)}</strong></article>
      </div>
      {!selectedMetric && <p role="status" className="market-comparison-note">Chưa có số liệu {spec.label.toLocaleLowerCase('vi-VN')} cấp xã trong bộ địa giới này. Các vùng có ranh giới vẫn được tô xám.</p>}
      <div className="province-ward-comparison-toolbar">
        {metricControl}
        {accessToken && result.statistics.area_count > 0 &&
          <MapSearchControl map={readyMap} areaID={province.id} boundaryCode={province.boundary_code} />}
      </div>
      <div className="province-ward-comparison-workspace">
      {accessToken && result.statistics.area_count > 0 ?
        <div className="market-choropleth-panel province-ward-demography-map">
          <MarketChoroplethMap accessToken={accessToken} result={result} selectedAreaID={selectedID}
            viewportBounds={province.bbox} onSelectArea={setSelectedID} onMapReady={setReadyMap}
            ariaLabel={spec.label + ' theo xã/phường trong ' + province.full_name} />
          <div className="market-map-legend">
            <strong>{spec.label} ({spec.unit})</strong>
            {result.statistics.min !== null && result.statistics.max !== null && <>
              <div className="market-map-legend-scale">
                {(result.statistics.min === result.statistics.max ? [COLORS[4]] : COLORS)
                  .map(color => <i key={color} style={{ backgroundColor: color, gridColumn: result.statistics.min === result.statistics.max ? '1 / -1' : undefined }} />)}
              </div>
              <div className="market-map-legend-labels">
                <span>{formatter.format(result.statistics.min)}</span><span>{formatter.format(result.statistics.max)}</span>
              </div>
            </>}
            <span className="market-map-no-data"><i /> Chưa có dữ liệu</span>
          </div>
          {selected && <div className="province-ward-map-controls">
          <div className="market-map-selection" aria-live="polite">
            <span>Mã địa bàn · {selected.ward.code}{selected.rank !== null ? ' · Hạng ' + integer.format(selected.rank) : ''}</span>
            <strong>{selected.ward.full_name}</strong>
            <p>{selected.value === null ? 'Chưa có dữ liệu' : formatter.format(selected.value) + ' ' + spec.unit}</p>
            <Link to={profileLink(selected.ward)}>Mở hồ sơ xã/phường →</Link>
          </div>
          </div>}
        </div>
      : <div className="province-ward-demography-empty">
        <p role="status">{!accessToken ? 'Chưa cấu hình khóa bản đồ. Có thể xem số liệu trong danh sách xã/phường.' : 'Chưa có ranh giới cấp xã để hiển thị bản đồ.'}</p>
      </div>}
      <section className="province-ward-ranking" aria-labelledby="province-ward-ranking-title">
        <header className="province-ward-ranking-heading">
          <div>
            <span className="eyebrow">Xếp hạng nội tỉnh</span>
            <h3 id="province-ward-ranking-title">{spec.label} theo xã, phường</h3>
            <p>Đơn vị: {spec.unit}</p>
          </div>
          <span className="province-ward-ranking-count">{integer.format(rankedCount)} / {integer.format(rows.length)} có số liệu</span>
        </header>
        {rankedRows.length > 0 ? <>
          <div className="province-ward-ranking-scroll" tabIndex={0} aria-label="Bảng xếp hạng, cuộn để xem tất cả địa bàn">
            <table className="province-ward-ranking-table">
              <thead>
                <tr><th scope="col">Hạng</th><th scope="col">Xã / phường</th><th scope="col" className="ranking-number">Giá trị</th></tr>
              </thead>
              <tbody>
                {rankedRows.map(row => <tr key={row.ward.id} className={row.ward.id === selectedID ? 'is-selected' : undefined}>
                  <td className="ranking-position">{row.rank === null ? '—' : integer.format(row.rank)}</td>
                  <td>
                    <button type="button" className="ranking-ward-button"
                      aria-pressed={row.ward.id === selectedID}
                      disabled={!row.geometry || !accessToken}
                      onClick={() => setSelectedID(row.ward.id)}>
                      <strong>{row.ward.full_name}</strong><small>{row.ward.code}{!row.geometry ? ' · Chưa có ranh giới' : ''}</small>
                    </button>
                  </td>
                  <td className="ranking-number">{row.value === null ? <span className="ranking-missing">Chưa có dữ liệu</span> : <>{formatter.format(row.value)} <small>{spec.unit}</small></>}</td>
                </tr>)}
              </tbody>
            </table>
          </div>
          <p className="market-comparison-note">Xếp từ cao đến thấp. Giá trị bằng nhau cùng hạng; địa bàn thiếu giá trị được đưa xuống cuối và không xếp hạng. Bấm tên địa bàn để chọn trên bản đồ (nếu có ranh giới).</p>
        </> : <p className="market-comparison-note">Chưa có danh sách xã/phường trong bộ địa giới đang chọn.</p>}
      </section>
      </div>
      <p className="market-comparison-note">
        Thang màu chia 5 khoảng đều từ thấp đến cao theo số liệu của các vùng có ranh giới. Màu xám là chưa có số liệu, không phải 0. {incomeMode ? 'Thu nhập bình quân đầu người theo năm, không phải GRDP bình quân đầu người; không cộng các mức thu nhập của xã/phường.' : metric === 'area' ? 'Diện tích theo bộ địa giới hiện tại, không phải số liệu theo năm.' : 'Không suy diễn dân số thời điểm khác.'}
      </p>
    </section>
  )
}
