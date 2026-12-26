/** Bảng xã/phường từ WardSummary: lọc, xếp thứ tự, phân trang, mở hồ sơ.
 * Chỉ dùng số liệu đã được API trả về; không suy ra dân số từ số liệu cấp tỉnh. */
import { useMemo, useState } from 'react'
import { Link } from 'react-router'
import type { ProvinceDetail, WardComparisonMetric, WardSummary } from '../types/geography'
import { slugifyVietnamese, wardPath } from '../utils/geographyPath'
import { useTemporalLink } from '../utils/temporalSelection'

interface WardListProps {
  province: ProvinceDetail
  wards: WardSummary[]
}
const types: Record<string, string> = { ward: 'Phường', commune: 'Xã', township: 'Thị trấn', special_zone: 'Đặc khu' }
const decimal = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 2 })
const integer = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 0 })
const collator = new Intl.Collator('vi-VN', { numeric: true })
const populationKey = 'snapshot:danang_map_ward_population'
const densityKey = 'snapshot:danang_map_ward_population_density'
type SortKey = 'name' | 'code' | 'type' | 'population' | 'area' | 'density'
const columns: { key: SortKey; label: string }[] = [
  { key: 'name', label: 'Tên đơn vị' }, { key: 'code', label: 'Mã' },
  { key: 'type', label: 'Loại' }, { key: 'population', label: 'Dân số' },
  { key: 'area', label: 'Diện tích' }, { key: 'density', label: 'Mật độ dân số' },
]
function valid(value: number | null | undefined): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}
function snapshotMetric(ward: WardSummary, key: string, period: string): WardComparisonMetric | undefined {
  const unit = key === populationKey ? 'người' : 'người/km²'
  const matched = (ward.comparison_metrics ?? []).filter(item =>
    item.metric_key === key && item.period_key === period && item.unit === unit)
  return matched.length === 1 ? matched[0] : undefined
}
function display(value: number | null | undefined, unit: string, whole = false) {
  return valid(value) ? `${(whole ? integer : decimal).format(value)} ${unit}` : '—'
}

export function WardList({ province, wards }: WardListProps) {
  const temporalLink = useTemporalLink()
  const [query, setQuery] = useState('')
  const [type, setType] = useState('')
  const [sort, setSort] = useState<{ key: SortKey; asc: boolean }>({ key: 'name', asc: true })
  const [page, setPage] = useState(0)
  const [pageSize, setPageSize] = useState(25)
  const snapshot = useMemo(() => {
    const all = wards.flatMap(ward => (ward.comparison_metrics ?? []).filter(item =>
      item.metric_key === populationKey || item.metric_key === densityKey))
    // Backend đã chọn một bản chụp cho cả tỉnh; không trộn kỳ hoặc nguồn nếu dữ liệu bất nhất.
    const periods = new Set(all.map(item => item.period_key))
    const sources = new Set(all.map(item => item.source_name))
    return periods.size === 1 && sources.size === 1 ? all[0] : undefined
  }, [wards])
  const period = snapshot?.period_key ?? ''
  const rows = useMemo(() => {
    const normalized = slugifyVietnamese(query)
    return wards.filter(ward =>
      (!type || ward.admin_type === type) &&
      (!normalized || slugifyVietnamese(`${ward.full_name} ${ward.code} ${types[ward.admin_type] ?? ward.admin_type}`).includes(normalized))
    ).map(ward => ({
      ward,
      name: ward.full_name, code: ward.code, type: types[ward.admin_type] ?? ward.admin_type,
      population: snapshotMetric(ward, populationKey, period)?.value ?? null,
      density: snapshotMetric(ward, densityKey, period)?.value ?? null,
      area: ward.area_km2,
    })).sort((a,b) => {
      const x = a[sort.key], y = b[sort.key]
      if (x == null || y == null) return x == null && y == null ? collator.compare(a.code,b.code) : x == null ? 1 : -1
      const cmp = typeof x === 'number' && typeof y === 'number' ? x-y : collator.compare(String(x),String(y))
      return (sort.asc ? cmp : -cmp) || collator.compare(a.code,b.code)
    })
  }, [wards, query, type, sort, period])
  const pageCount = Math.max(1, Math.ceil(rows.length / pageSize))
  const currentPage = Math.min(page, pageCount - 1)
  const start = currentPage * pageSize
  const visible = rows.slice(start, start + pageSize)
  const availableTypes = [...new Set(wards.map(ward => ward.admin_type))]

  return (
    <section className="ward-directory ward-table-section" aria-labelledby="ward-list-title">
      <div className="section-heading section-heading-row">
        <div><span className="eyebrow">Đơn vị trực thuộc</span><h2 id="ward-list-title">Danh sách xã, phường</h2></div>
        <span className="result-count">{integer.format(rows.length)} / {integer.format(wards.length)} kết quả</span>
      </div>
      <div className="ward-table-toolbar">
        <label className="ward-table-search"><span>Tìm kiếm</span>
          <input type="search" placeholder="Nhập tên hoặc mã xã/phường…" value={query}
            onChange={event => { setQuery(event.target.value); setPage(0) }} />
        </label>
        <label><span>Loại đơn vị</span><select value={type} onChange={event => { setType(event.target.value); setPage(0) }}>
          <option value="">Tất cả</option>
          {availableTypes.map(item => <option key={item} value={item}>{types[item] ?? item}</option>)}
        </select></label>
        <label><span>Số dòng / trang</span><select value={pageSize} onChange={event => { setPageSize(Number(event.target.value)); setPage(0) }}>
          {[25,50,100].map(size => <option key={size} value={size}>{size}</option>)}
        </select></label>
        <button type="button" className="ward-table-reset" onClick={() => { setQuery(''); setType(''); setSort({key:'name',asc:true}); setPageSize(25); setPage(0) }}>Xóa bộ lọc</button>
      </div>
      {snapshot && <p className="ward-table-source">{snapshot.period_label} · {snapshot.source_name}. Diện tích: dữ liệu GIS theo địa giới.</p>}
      {!snapshot && <p className="ward-table-source">Chưa có bộ số liệu dân số cấp xã đồng nhất. Dấu — là chưa có dữ liệu.</p>}
      {visible.length ? (
        <div className="ward-table-scroll" tabIndex={0} aria-label="Bảng xã phường, cuộn ngang nếu cần">
          <table className="ward-table">
            <thead><tr><th scope="col">#</th>
              {columns.map(col => <th scope="col" key={col.key} aria-sort={sort.key === col.key ? (sort.asc ? 'ascending' : 'descending') : 'none'}>
                <button type="button" onClick={() => { setSort(prev => ({key: col.key, asc: prev.key === col.key ? !prev.asc : ['name','code','type'].includes(col.key)})); setPage(0) }}>
                  {col.label} <span aria-hidden="true">{sort.key === col.key ? (sort.asc ? '↑' : '↓') : '↕'}</span>
                </button>
              </th>)}<th scope="col">Chi tiết</th></tr></thead>
            <tbody>{visible.map((row,index) => {
              const href = temporalLink(wardPath(province.code,province.name,row.ward.code,row.ward.name))
              return <tr key={row.ward.id}>
                <td className="ward-row-number">{start+index+1}</td>
                <td><Link className={`ward-table-name ward-type-${row.ward.admin_type}`} to={href}>{row.name}</Link>
                  {row.ward.postal_code && <small className="ward-table-meta">Mã bưu chính: {row.ward.postal_code}</small>}
                </td>
                <td className="ward-table-code">{row.code}</td>
                <td><span className={`ward-table-badge ward-type-${row.ward.admin_type}`}>{row.type}</span></td>
                <td className="ward-table-number">{display(row.population,'người',true)}</td>
                <td className="ward-table-number">{display(row.area,'km²')}</td>
                <td className="ward-table-number">{display(row.density,'người/km²')}</td>
                <td><Link className="ward-table-detail" to={href}>Mở hồ sơ ↗</Link></td>
              </tr>
            })}</tbody>
          </table>
        </div>
      ) : <p className="empty-panel">{wards.length ? 'Không tìm thấy đơn vị phù hợp.' : 'Chưa có danh mục đơn vị cấp xã trong bộ địa giới này.'}</p>}
      <div className="ward-table-pagination">
        <span>Hiển thị {rows.length ? start+1 : 0}–{Math.min(start+pageSize,rows.length)} / {rows.length}</span>
        <div><button type="button" disabled={currentPage === 0} onClick={() => setPage(currentPage-1)}>‹ Trước</button>
          <strong>Trang {currentPage+1} / {pageCount}</strong>
          <button type="button" disabled={currentPage >= pageCount-1} onClick={() => setPage(currentPage+1)}>Sau ›</button></div>
      </div>
    </section>
  )
}
