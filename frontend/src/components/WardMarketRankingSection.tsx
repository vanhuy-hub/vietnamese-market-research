/**
 * So sánh chỉ tiêu giữa các đơn vị cấp xã trong cùng tỉnh và bộ địa giới.
 * Input: danh sách xã có Gold metrics, GeoJSON cấp xã và hồ sơ tỉnh cha.
 * Output: choropleth, thứ hạng, bộ lọc chỉ tiêu/kỳ dữ liệu; không bù giá trị thiếu bằng 0.
 */
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'

import { getProvinceByCode, getProvinceWardBoundaries, listProvinceWards } from '../api/geographyApi'
import type { MapBBox, WardBoundaryFeatureCollection, WardComparisonMetric, WardDetail, WardSummary } from '../types/geography'
import type { MarketMapLayerResult } from '../types/market'
import { wardPath } from '../utils/geographyPath'
import { useTemporalLink } from '../utils/temporalSelection'
import { MarketChoroplethMap } from './MarketChoroplethMap'
import { MapSearchControl } from './MapSearchControl'
import type wemapgl from 'wemap-gl-js'

const COLORS = ['#e8f5e9', '#b8dfc2', '#72bd8a', '#2f8f58', '#145c37']
const PAGE_SIZE = 10
const formatDecimal = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 2 })
const formatInteger = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 0 })

interface WardData {
  wards: WardSummary[]
  boundaries: WardBoundaryFeatureCollection
  bbox: MapBBox
  provinceID: number
}

function validValue(value: number | null | undefined): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

function metricValues(ward: WardSummary): WardComparisonMetric[] {
  return [
    ...(ward.comparison_metrics ?? []),
    {
      metric_key: 'geometry:area', metric_name: 'Diện tích', unit: 'km²',
      period_key: 'boundary', period_label: 'Theo bộ địa giới', source_name: 'Dữ liệu địa giới GIS',
      value: ward.area_km2,
    },
  ]
}

function formatValue(value: number, unit: string) {
  const integerUnits = ['người', 'cái', 'hộ', 'doanh nghiệp', 'đơn vị', 'cơ sở']
  return (integerUnits.includes(unit.trim().toLocaleLowerCase('vi-VN')) ? formatInteger : formatDecimal).format(value)
}

export function WardMarketRankingSection({ ward, accessToken }: { ward: WardDetail; accessToken: string }) {
  const parentCode = ward.parent_code ?? ''
  const parentName = ward.parent_name ?? ''
  const temporalLink = useTemporalLink()
  const [readyMap, setReadyMap] = useState<InstanceType<typeof wemapgl.Map> | null>(null)
  const [data, setData] = useState<WardData | null>(null)
  const [failure, setFailure] = useState('')
  const [retry, setRetry] = useState(0)
  const [metricKey, setMetricKey] = useState('snapshot:danang_map_ward_population')
  const [periodKey, setPeriodKey] = useState('')
  const [order, setOrder] = useState<'desc' | 'asc'>('desc')
  const [page, setPage] = useState(0)
  const [selectedID, setSelectedID] = useState(ward.id)

  useEffect(() => {
    if (!parentCode) return
    const controller = new AbortController()
    void Promise.all([
      listProvinceWards(parentCode, controller.signal, ward.boundary_code),
      getProvinceWardBoundaries(parentCode, controller.signal, ward.boundary_code),
      getProvinceByCode(parentCode, controller.signal, ward.boundary_code),
    ]).then(([wards, boundaries, province]) => {
      if (!controller.signal.aborted) {
        setData({ wards, boundaries, bbox: province.bbox, provinceID: province.id })
        setFailure('')
      }
    }).catch((err: unknown) => {
      if (!controller.signal.aborted) setFailure(err instanceof Error ? err.message : 'Không tải được dữ liệu cấp xã.')
    })
    return () => controller.abort()
  }, [parentCode, ward.boundary_code, retry])

  const options = useMemo(() => {
    const groups = new Map<string, Map<string, WardComparisonMetric>>()
    for (const item of data?.wards ?? []) {
      for (const metric of metricValues(item)) {
        if (!validValue(metric.value)) continue
        if (!groups.has(metric.metric_key)) groups.set(metric.metric_key, new Map())
        groups.get(metric.metric_key)!.set(metric.period_key, metric)
      }
    }
    return groups
  }, [data])
  const effectiveKey = options.has(metricKey) ? metricKey : options.keys().next().value ?? ''
  const periods = [...(options.get(effectiveKey)?.values() ?? [])].sort((a, b) => b.period_key.localeCompare(a.period_key))
  const selectedMetric = periods.find(item => item.period_key === periodKey) ?? periods[0]
  const effectivePeriod = selectedMetric?.period_key ?? ''
  const unit = selectedMetric?.unit ?? ''

  const rows = useMemo(() => {
    return (data?.wards ?? []).map(item => {
      const matching = metricValues(item).filter(m => m.metric_key === effectiveKey && m.period_key === effectivePeriod)
      const value = matching.length === 1 && validValue(matching[0].value) ? matching[0].value : null
      return { area: item, value }
    })
  }, [data, effectiveKey, effectivePeriod])

  const ranked = useMemo(() => {
    const available = rows.flatMap(row => row.value === null ? [] : [{ ...row, value: row.value }])
    available.sort((a, b) => (order === 'desc' ? b.value - a.value : a.value - b.value)
      || a.area.code.localeCompare(b.area.code))
    let rank = 0
    return available.map((row, index) => {
      if (index === 0 || row.value !== available[index - 1].value) rank = index + 1
      return { ...row, rank }
    })
  }, [rows, order])

  const result = useMemo<Pick<MarketMapLayerResult, 'statistics' | 'layer'> | null>(() => {
    if (!data) return null
    const geom = new Map(data.boundaries.features.map(feature => [feature.id, feature.geometry]))
    const values = rows.flatMap(row => row.value === null ? [] : [row.value])
    return {
      statistics: { area_count: rows.length, data_count: values.length, no_data_count: rows.length - values.length,
        min: values.length ? Math.min(...values) : null, max: values.length ? Math.max(...values) : null },
      layer: { type: 'FeatureCollection', features: rows.map(({ area, value }) => ({
        type: 'Feature', id: area.id, geometry: geom.get(area.id) ?? null,
        properties: { area_id: area.id, code: area.code, name: area.name, full_name: area.full_name,
          value, unit, has_data: value !== null },
      })) },
    }
  }, [data, rows, unit])

  const selected = rows.find(row => row.area.id === selectedID)
  const currentRank = ranked.find(row => row.area.id === ward.id)
  const selectedRank = ranked.find(row => row.area.id === selectedID)
  const pageCount = Math.ceil(ranked.length / PAGE_SIZE)
  const offset = Math.min(page, Math.max(0, pageCount - 1)) * PAGE_SIZE

  function selectArea(id: number) {
    setSelectedID(id)
    const index = ranked.findIndex(row => row.area.id === id)
    if (index >= 0) setPage(Math.floor(index / PAGE_SIZE))
  }

  return (
    <section className="market-comparison-section" aria-labelledby="ward-ranking-title">
      <div className="market-comparison-heading">
        <div>
          <span className="eyebrow">So sánh các xã/phường cùng tỉnh</span>
          <h2 id="ward-ranking-title">Bản đồ và xếp hạng chỉ tiêu</h2>
          <p>So sánh trong {parentName}, cùng chỉ tiêu, kỳ dữ liệu và bộ địa giới.</p>
        </div>
        <span className="market-comparison-boundary">{ward.boundary_name}</span>
      </div>
      {failure ? <div className="market-comparison-error" role="alert">{failure}<button type="button" onClick={() => { setFailure(''); setRetry(value => value + 1) }}>Thử lại</button></div>
        : !data ? <p role="status">Đang tải dữ liệu so sánh cấp xã…</p>
        : <>
          <div className="market-comparison-controls">
            <label><span>Chỉ tiêu</span><select value={effectiveKey}
              onChange={event => { setMetricKey(event.target.value); setPeriodKey(''); setPage(0); setSelectedID(ward.id) }}>
              {[...options.entries()].map(([key, items]) => {
                const metric = items.values().next().value!
                return <option key={key} value={key}>{metric.metric_name} ({metric.unit}){key.startsWith('annual:') ? ' · ' + metric.source_name : ''}</option>
              })}
            </select></label>
            <label><span>Kỳ dữ liệu</span><select value={effectivePeriod}
              onChange={event => { setPeriodKey(event.target.value); setPage(0); setSelectedID(ward.id) }}>
              {periods.map(item => <option key={item.period_key} value={item.period_key}>{item.period_label}</option>)}
            </select></label>
            <label><span>Xếp hạng</span><select value={order} onChange={event => { setOrder(event.target.value as 'desc' | 'asc'); setPage(0) }}>
              <option value="desc">Cao nhất trước</option><option value="asc">Thấp nhất trước</option>
            </select></label>
          </div>
          {result && <div className="market-comparison-stats">
            <article><span>Đơn vị cấp xã</span><strong>{result.statistics.area_count}</strong></article>
            <article><span>Có dữ liệu</span><strong>{result.statistics.data_count}</strong></article>
            <article><span>Thiếu dữ liệu</span><strong>{result.statistics.no_data_count}</strong></article>
            <article><span>Hạng {ward.full_name}</span><strong>{currentRank ? `#${currentRank.rank}/${ranked.length}` : '—'}</strong></article>
          </div>}
          {accessToken && <MapSearchControl map={readyMap} areaID={data.provinceID} boundaryCode={ward.boundary_code} />}
          <div className="market-comparison-workspace">
            <div className="market-choropleth-panel">
              {accessToken ? <MarketChoroplethMap accessToken={accessToken} result={result} selectedAreaID={selectedID}
                focusedAreaID={ward.id} viewportBounds={data.bbox} onSelectArea={selectArea} onMapReady={setReadyMap} ariaLabel="Bản đồ xếp hạng các xã/phường trong tỉnh" />
                : <div className="map-unavailable">Thiếu WEMAP_ACCESS_TOKEN; vẫn có thể xem bảng xếp hạng.</div>}
              {accessToken && result && <div className="market-map-legend">
                <div className="market-map-legend-scale">{COLORS.map(color => <i key={color} style={{ backgroundColor: color }} />)}</div>
                <div className="market-map-legend-labels">
                  <span>{result.statistics.min === null ? 'Thấp' : formatValue(result.statistics.min, unit)}</span>
                  <span>{result.statistics.max === null ? 'Cao' : formatValue(result.statistics.max, unit)}</span>
                </div><span className="market-map-no-data"><i /> Không có dữ liệu</span>
              </div>}
              {selected && <div className="market-map-selection" aria-live="polite">
                <span>{selected.area.code}{selectedRank ? ' · Hạng ' + selectedRank.rank : ''}</span>
                <strong>{selected.area.full_name}</strong>
                <p>{selected.value === null ? 'Chưa có dữ liệu' : formatValue(selected.value, unit) + ' ' + unit}</p>
                {selected.area.id !== ward.id ? <Link to={temporalLink(wardPath(parentCode, parentName, selected.area.code, selected.area.name))}>Mở hồ sơ xã/phường →</Link> : <small>Địa phương đang xem</small>}
              </div>}
            </div>
            <aside className="market-ranking-panel">
              <div className="market-ranking-heading"><div><span className="eyebrow">Bảng xếp hạng</span><h3>{selectedMetric?.metric_name ?? 'Chưa có chỉ tiêu'}</h3></div><span>{ranked.length} có dữ liệu</span></div>
              {currentRank && <div className="market-ranking-pagination ward-ranking-jump"><button type="button" onClick={() => selectArea(ward.id)}>Xem hạng của {ward.full_name}</button></div>}
              {ranked.length > 0 ? <ol className="market-ranking-list">
                {ranked.slice(offset, offset + PAGE_SIZE).map(item => <li key={item.area.id} className={item.area.id === ward.id ? 'is-current' : ''}>
                  <button type="button" aria-pressed={item.area.id === selectedID} onClick={() => selectArea(item.area.id)}>
                    <span className="market-ranking-position">#{item.rank}</span>
                    <span className="market-ranking-name"><strong>{item.area.full_name}</strong><small>{item.area.id === ward.id ? 'Đang xem' : item.area.id === selectedID ? 'Đã chọn' : item.area.code}</small></span>
                    <span className="market-ranking-value"><strong>{formatValue(item.value, unit)}</strong><small>{unit}</small></span>
                  </button>
                </li>)}
              </ol> : <div className="market-ranking-empty">Không có dữ liệu để xếp hạng.</div>}
              {ranked.length > 0 && <div className="market-ranking-pagination">
                <button type="button" disabled={offset === 0} onClick={() => setPage(Math.max(0, offset / PAGE_SIZE - 1))}>← Trước</button>
                <span>{offset + 1}–{Math.min(offset + PAGE_SIZE, ranked.length)} / {ranked.length}</span>
                <button type="button" disabled={offset + PAGE_SIZE >= ranked.length} onClick={() => setPage(offset / PAGE_SIZE + 1)}>Sau →</button>
              </div>}
            </aside>
          </div>
          <p className="market-comparison-note">
            {selectedMetric && <>Nguồn: {selectedMetric.source_name} · {selectedMetric.period_label}. </>}
            {effectiveKey.startsWith('annual:income_per_capita_annual:') && <>Thu nhập bình quân đầu người theo năm, không phải GRDP bình quân đầu người. </>}
            Chỉ xếp hạng đơn vị có dữ liệu; giá trị bằng nhau cùng hạng. Thiếu polygon không loại khỏi bảng xếp hạng.
          </p>
        </>}
    </section>
  )
}
