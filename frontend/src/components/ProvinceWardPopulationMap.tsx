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

type Metric = 'population' | 'density' | 'income'

const METRICS = {
  population: { label: 'Dân số', unit: 'người', snapshot: 'snapshot:danang_map_ward_population', annual: 'annual:population:' },
  density: { label: 'Mật độ dân số', unit: 'người/km²', snapshot: 'snapshot:danang_map_ward_population_density', annual: 'annual:population_density:' },
  income: { label: 'Thu nhập bình quân đầu người', unit: 'triệu đồng/người/năm', snapshot: '', annual: 'annual:income_per_capita_annual:' },
} as const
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
    ((spec.snapshot !== '' && metric.metric_key === spec.snapshot) || metric.metric_key.startsWith(spec.annual))
}

interface Props {
  province: ProvinceDetail
  wards: WardSummary[]
  boundaries: WardBoundaryFeatureCollection
  accessToken: string
  mode?: 'demography' | 'income'
}

export function ProvinceWardPopulationMap({ province, wards, boundaries, accessToken, mode = 'demography' }: Props) {
  const incomeMode = mode === 'income'
  const temporalLink = useTemporalLink()
  const [metric, setMetric] = useState<Metric>(incomeMode ? 'income' : 'population')
  const [chosenGroup, setChosenGroup] = useState('')
  const [selectedID, setSelectedID] = useState<number | null>(null)
  const [readyMap, setReadyMap] = useState<InstanceType<typeof wemapgl.Map> | null>(null)
  const spec = METRICS[metric]
  const formatter = metric === 'population' ? integer : decimal

  const groups = useMemo(() => {
    const byKey = new Map<string, WardComparisonMetric>()
    for (const ward of wards) {
      for (const item of ward.comparison_metrics ?? []) {
        if (isMetric(item, metric)) byKey.set(groupKey(item), item)
      }
    }
    return [...byKey.entries()].sort((a,b) =>
      Number(b[1].metric_key.startsWith('snapshot:')) - Number(a[1].metric_key.startsWith('snapshot:'))
      || b[1].period_key.localeCompare(a[1].period_key, 'vi-VN', { numeric: true })
      || a[1].source_name.localeCompare(b[1].source_name, 'vi-VN'))
  }, [wards, metric])
  const effectiveGroup = groups.find(([key]) => key === chosenGroup) ?? groups[0]
  const activeKey = effectiveGroup?.[0] ?? ''
  const selectedMetric = effectiveGroup?.[1]
  const officialIncome = incomeMode && selectedMetric?.period_key === '2026' && selectedMetric.source_name.includes('ward_income_6019_2026')
  const sourceLabel = officialIncome ? 'UBND thành phố Đà Nẵng · QĐ 6019/QĐ-UBND ngày 23/12/2026' : selectedMetric?.source_name

  const rows = useMemo(() => {
    const geometries = new Map(boundaries.features.map(feature => [feature.id, feature.geometry]))
    return wards.map(ward => {
      const values = (ward.comparison_metrics ?? []).filter(item => groupKey(item) === activeKey)
      return { ward, geometry: geometries.get(ward.id) ?? null,
        value: values.length === 1 && valid(values[0].value) ? values[0].value : null }
    })
  }, [wards, boundaries, activeKey])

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
  const selected = rows.find(row => row.ward.id === selectedID)
  const noGeometryCount = rows.length - result.statistics.area_count

  return (
    <section className="market-comparison-section province-ward-demography" aria-labelledby="province-ward-demography-title">
      <div className="market-comparison-heading">
        <div>
          <span className="eyebrow">{incomeMode ? 'Mức sống địa phương' : 'Phân bố dân cư'}</span>
          <h2 id="province-ward-demography-title">{incomeMode ? 'Bản đồ thu nhập bình quân đầu người' : 'Bản đồ dân số xã, phường'}</h2>
          <p>So sánh giữa các đơn vị trực thuộc {province.full_name}, trong cùng bộ địa giới và kỳ dữ liệu.</p>
        </div>
        <span className="market-comparison-boundary">{province.boundary_name}</span>
      </div>
      <div className="province-ward-demography-controls">
        <div className="province-ward-demography-switch" role="group" aria-label="Chỉ tiêu bản đồ">
          {(incomeMode ? (['income'] as const) : (['population', 'density'] as const)).map(item =>
            <button key={item} type="button" aria-pressed={metric === item}
              onClick={() => { setMetric(item); setChosenGroup('') }}>
              {METRICS[item].label}
            </button>)}
        </div>
        {groups.length > 0 && <label className="province-ward-demography-period">
          <span>Kỳ dữ liệu / nguồn</span>
          <select value={activeKey} onChange={event => setChosenGroup(event.target.value)}>
            {groups.map(([key, item]) => <option key={key} value={key}>{item.period_label} · {item.source_name}</option>)}
          </select>
        </label>}
      </div>
      <div className="market-comparison-stats">
        <article><span>Đơn vị cấp xã</span><strong>{integer.format(rows.length)}</strong></article>
        <article><span>Có dữ liệu trên bản đồ</span><strong>{integer.format(result.statistics.data_count)}</strong></article>
        <article><span>Chưa có số liệu trên bản đồ</span><strong>{integer.format(result.statistics.no_data_count)}</strong></article>
        <article><span>Chưa có ranh giới</span><strong>{integer.format(noGeometryCount)}</strong></article>
      </div>
      {!selectedMetric && <p role="status" className="market-comparison-note">Chưa có số liệu {spec.label.toLocaleLowerCase('vi-VN')} cấp xã trong bộ địa giới này. Các vùng có ranh giới vẫn được tô xám.</p>}
      {accessToken && result.statistics.area_count > 0 ? <>
        <MapSearchControl map={readyMap} areaID={province.id} boundaryCode={province.boundary_code} />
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
          {selected && <div className="market-map-selection" aria-live="polite">
            <span>Mã địa bàn · {selected.ward.code}</span>
            <strong>{selected.ward.full_name}</strong>
            <p>{selected.value === null ? 'Chưa có dữ liệu' : formatter.format(selected.value) + ' ' + spec.unit}</p>
            {selectedMetric && <small>{selectedMetric.period_label}</small>}
            <Link to={temporalLink(wardPath(province.code, province.name, selected.ward.code, selected.ward.name) + (incomeMode ? '?tab=kinh-te' + (selectedMetric ? '&year=' + encodeURIComponent(selectedMetric.period_key) : '') : ''))}>Mở hồ sơ xã/phường →</Link>
          </div>}
        </div>
      </> : <div className="province-ward-demography-empty" role="status">
        {!accessToken ? 'Chưa cấu hình khóa bản đồ. Có thể xem số liệu trong danh sách xã/phường.' : 'Chưa có ranh giới cấp xã để hiển thị bản đồ.'}
      </div>}
      <p className="market-comparison-note">
        {selectedMetric && <>Nguồn: {sourceLabel} · {selectedMetric.period_label}{officialIncome ? ' (kết quả thực hiện)' : ''}. </>}
        Thang màu chia 5 khoảng đều từ thấp đến cao theo số liệu của các vùng có ranh giới. Màu xám là chưa có số liệu, không phải 0. {incomeMode ? 'Thu nhập bình quân đầu người theo năm, không phải GRDP bình quân đầu người; không cộng các mức thu nhập của xã/phường.' : 'Không suy diễn dân số thời điểm khác.'}
      </p>
    </section>
  )
}
