/** Thống kê diện tích đã cắt theo địa giới, tách riêng từng lớp và lần nhập. */
import { Fragment, useEffect, useRef, useState } from 'react'
import type { AdminAreaDetail } from '../types/geography'
import type { PlanningCoverage, PlanningLayer } from '../types/planning'
import { getPlanningCoverage } from '../api/planningApi'
import './PlanningCoverageSection.css'

const POLYGON_LAND_IDS = new Set([4, 5, 6])
const ROAD_IDS = new Set([0, 1, 2])
// Lớp 4 chứa nhiều vùng chi tiết nhất. Xếp cuối nếu không phải lớp được chọn.
const FETCH_ORDER = [5, 6, 8, 7, 1, 2, 3, 0, 4]
const ROW_GROUPS = [
  { title: 'Quy hoạch chung', ids: [5, 1] },
  { title: 'Quy hoạch phân khu', ids: [6, 8, 2] },
  { title: 'Quy hoạch chi tiết và kiến trúc', ids: [4, 7, 0, 3] },
]
const FORMAT = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 2 })
type Entry =
  | { state: 'loading' }
  | { state: 'ready'; data: PlanningCoverage }
  | { state: 'error'; message: string }
type Entries = Partial<Record<number, Entry>>

function finite(value: number | null | undefined): value is number {
  return typeof value === 'number' && Number.isFinite(value)
}

function number(value: number | null | undefined): string {
  return finite(value) ? FORMAT.format(value) : '—'
}

function percent(value: number | null | undefined): string {
  if (!finite(value)) return '—'
  if (value > 0 && value < 0.01) return '< 0,01%'
  return FORMAT.format(value) + '%'
}

function areaText(value: number | null | undefined): string {
  if (!finite(value)) return '—'
  if (value > 0 && value < 0.01) {
    const hectares = value * 100
    return hectares < 0.01 ? '< 0,01 ha' : FORMAT.format(hectares) + ' ha'
  }
  return FORMAT.format(value) + ' km²'
}

function lengthText(value: number | null | undefined): string {
  if (!finite(value)) return '—'
  if (value > 0 && value < 0.01) {
    const metres = value * 1000
    return metres < 0.01 ? '< 0,01 m' : FORMAT.format(metres) + ' m'
  }
  return FORMAT.format(value) + ' km'
}

function dateText(value: string): string {
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? 'Không rõ ngày' : parsed.toLocaleDateString('vi-VN', { timeZone: 'Asia/Ho_Chi_Minh' })
}

function sourceHref(value: string): string | undefined {
  try {
    const parsed = new URL(value)
    return parsed.protocol === 'https:' && parsed.hostname === 'thongtinquyhoachxaydung.danang.gov.vn' ? parsed.href : undefined
  } catch {
    return undefined
  }
}

/**
 * Cache in-memory theo run_id của địa bàn đang mở. Chỉ một request thống kê
 * chạy tại một thời điểm; ưu tiên lớp đang xem trước mỗi lượt tiếp theo.
 * Request đang chạy vẫn được dùng vì thuộc cùng địa bàn/run, không hủy rồi
 * tải lại khi đổi lớp. Hủy khi đổi địa bàn/danh mục hoặc component unmount.
 */
function usePlanningCoverage(areaID: number, boundaryCode: string, layers: PlanningLayer[], activeRunID: number | null) {
  const [entries, setEntries] = useState<Entries>({})
  const preferredRun = useRef(activeRunID)
  const retryRun = useRef<(run: number) => void>(() => undefined)

  useEffect(() => { preferredRun.current = activeRunID }, [activeRunID])

  useEffect(() => {
    let stopped = false
    let timer: ReturnType<typeof setTimeout> | undefined
    let controller: AbortController | undefined
    let running = false
    const cache: Entries = {}
    const retryQueue = new Set<number>()
    const runs = [...layers].sort((a, b) => {
      const aIndex = FETCH_ORDER.indexOf(a.layer_id)
      const bIndex = FETCH_ORDER.indexOf(b.layer_id)
      return (aIndex >= 0 ? aIndex : FETCH_ORDER.length) - (bIndex >= 0 ? bIndex : FETCH_ORDER.length)
    })
    setEntries({})

    function publish(run: number, entry: Entry) {
      if (stopped) return
      cache[run] = entry
      setEntries({ ...cache })
    }

    function schedule(delay = 150) {
      if (stopped || running || timer !== undefined || !runs.some(item => !cache[item.run_id])) return
      timer = setTimeout(() => {
        timer = undefined
        void next()
      }, delay)
    }

    async function next() {
      if (stopped || running) return
      const pending = runs.filter(item => !cache[item.run_id])
      const layer = pending.find(item => item.run_id === preferredRun.current)
        ?? pending.find(item => retryQueue.has(item.run_id))
        ?? pending[0]
      if (!layer) return
      retryQueue.delete(layer.run_id)
      running = true
      const request = new AbortController()
      controller = request
      publish(layer.run_id, { state: 'loading' })
      try {
        const result = await getPlanningCoverage(areaID, boundaryCode, layer.run_id, request.signal)
        if (stopped || request.signal.aborted) return
        if (result.area_id !== areaID || result.run_id !== layer.run_id || result.layer_id !== layer.layer_id) {
          throw new Error('Kết quả không khớp địa bàn hoặc bản chụp đang xem.')
        }
        publish(layer.run_id, { state: 'ready', data: result })
      } catch (error: unknown) {
        if (stopped || request.signal.aborted) return
        publish(layer.run_id, { state: 'error', message: error instanceof Error ? error.message : 'Không tải được thống kê.' })
      } finally {
        if (controller === request) controller = undefined
        running = false
        schedule()
      }
    }

    retryRun.current = run => {
      if (stopped || cache[run]?.state !== 'error') return
      delete cache[run]
      retryQueue.add(run)
      setEntries({ ...cache })
      schedule(0)
    }
    // Bản đồ có thể mount ngay; truy vấn không gian toàn địa bàn chạy nền.
    schedule(400)
    return () => {
      stopped = true
      if (timer !== undefined) clearTimeout(timer)
      controller?.abort()
      retryRun.current = () => undefined
    }
  }, [areaID, boundaryCode, layers])

  return { entries, retry: (run: number) => retryRun.current(run) }
}

function CoverageProgress({ value }: { value: number | null }) {
  if (!finite(value)) return <span className="planning-coverage-muted">Chưa tính được tỷ lệ</span>
  return <div className="planning-coverage-progress-row">
    <progress aria-label="Tỷ lệ diện tích địa giới được phủ bởi lớp này" value={Math.min(100, Math.max(0, value))} max={100} />
    <strong>{percent(value)}</strong>
  </div>
}

function LandTypeTable({ data }: { data: PlanningCoverage }) {
  const items = [...data.land_types].sort((a, b) => b.area_km2 - a.area_km2 || a.label.localeCompare(b.label, 'vi-VN'))
  return <div className="planning-coverage-land">
    <div className="planning-coverage-land-head">
      <div>
        <strong>Cơ cấu diện tích theo loại đất</strong>
        <p>Từng loại được hợp nhất phần polygon giao nhau trong chính loại đó, sau khi cắt theo địa bàn.</p>
      </div>
      <span className="planning-coverage-chip">{number(items.length)} loại có diện tích</span>
    </div>
    {items.length === 0 ? <p className="planning-coverage-muted">Không có nhóm loại đất có diện tích đo được trong bản chụp này.</p> :
      <div className="planning-coverage-scroll">
        <table>
          <thead><tr><th scope="col">Loại đất</th><th scope="col">Diện tích</th><th scope="col">% địa bàn</th><th scope="col">% diện tích lớp phủ</th><th scope="col">Đối tượng</th></tr></thead>
          <tbody>{items.map(item => <tr key={item.code}>
            <th scope="row"><span>{item.label || 'Chưa phân loại'}</span>{item.code && !item.code.startsWith('raw:') && item.code !== '__unknown__' && <small>Mã {item.code}</small>}</th>
            <td>{areaText(item.area_km2)}</td>
            <td>{percent(item.share_of_area_pct)}</td>
            <td>{percent(item.share_of_coverage_pct)}</td>
            <td>{number(item.feature_count)}</td>
          </tr>)}</tbody>
        </table>
      </div>}
    <p className="planning-coverage-muted">Các loại đất khác nhau có thể chồng lấn. Tổng diện tích hoặc tỷ lệ của các loại có thể lớn hơn diện tích phủ đã hợp nhất của lớp; không cộng thành diện tích đất sử dụng thực tế.</p>
  </div>
}

export function PlanningCoverageSection({ area, layers, activeRunID, layerLabels, onSelectRun }: {
  area: AdminAreaDetail
  layers: PlanningLayer[]
  activeRunID: number | null
  layerLabels: Record<number, string>
  onSelectRun: (run: number) => void
}) {
  const { entries, retry } = usePlanningCoverage(area.id, area.boundary_code, layers, activeRunID)
  const [expanded, setExpanded] = useState<Set<number>>(() => new Set(activeRunID === null ? [] : [activeRunID]))

  useEffect(() => {
    if (activeRunID !== null) setExpanded(previous => {
      if (previous.has(activeRunID)) return previous
      return new Set([...previous, activeRunID])
    })
  }, [activeRunID])

  const byLayer = new Map(layers.map(layer => [layer.layer_id, layer]))
  const ready = layers.flatMap(layer => {
    const entry = entries[layer.run_id]
    return entry?.state === 'ready' ? [entry.data] : []
  })
  const currentReady = ready.find(data => data.run_id === activeRunID && data.area_km2 > 0) ?? ready.find(data => data.area_km2 > 0)
  const errorCount = layers.filter(layer => entries[layer.run_id]?.state === 'error').length
  const missingCount = 9 - [...byLayer.keys()].filter(id => id >= 0 && id <= 8).length
  const pendingCount = layers.length - ready.length - errorCount
  const toggle = (run: number) => setExpanded(previous => {
    const next = new Set(previous)
    if (next.has(run)) next.delete(run)
    else next.add(run)
    return next
  })

  return <section className="planning-coverage" aria-labelledby="planning-coverage-title">
    <div className="planning-coverage-heading">
      <div><span className="planning-kicker">Thống kê diện tích quy hoạch</span><h3 id="planning-coverage-title">Phạm vi dữ liệu quy hoạch theo địa bàn</h3><p>Kết quả tính theo toàn bộ ranh giới {area.full_name}, không thay đổi khi phóng to hoặc kéo bản đồ.</p></div>
      <span className="planning-coverage-chip is-status" role="status">{number(ready.length)}/{number(layers.length)} lớp đã tính{pendingCount > 0 ? ' · đang tải' : ''}</span>
    </div>
    <div className="planning-coverage-summary">
      <div className="planning-coverage-card is-area"><span>Diện tích địa giới dùng làm mẫu số (GIS)</span><strong>{currentReady ? areaText(currentReady.area_km2) : '—'}</strong><small>Tính từ hình học địa giới hiện hành, kể cả phần đảo/vùng ngoài khơi nếu hiện diện trong polygon. Có thể khác số liệu công bố.</small></div>
      <div className="planning-coverage-card"><span>Lớp đã có bản chụp nhập kho</span><strong>{number(9 - missingCount)} / 9</strong><small>{missingCount > 0 ? number(missingCount) + ' lớp chưa nhập' : 'Đủ danh mục 9 lớp'}</small></div>
      <div className="planning-coverage-card"><span>Trạng thái thống kê</span><strong>{pendingCount > 0 ? number(pendingCount) + ' đang chờ' : errorCount > 0 ? number(errorCount) + ' lỗi' : layers.length ? 'Đã tải xong' : 'Chưa nhập'}</strong><small>Chỉ tải một lớp mỗi lượt, ưu tiên lớp đang xem.{errorCount > 0 && ' Có thể tải lại lớp bị lỗi.'}</small></div>
    </div>
    <div className="planning-coverage-groups">
      {ROW_GROUPS.map(group => <div className="planning-coverage-group" key={group.title}>
        <h4>{group.title}</h4>
        {group.ids.map(id => {
          const layer = byLayer.get(id)
          const entry = layer ? entries[layer.run_id] : undefined
          const data = entry?.state === 'ready' ? entry.data : undefined
          const road = ROAD_IDS.has(id)
          const land = POLYGON_LAND_IDS.has(id)
          const isActive = layer?.run_id === activeRunID
          const isExpanded = Boolean(layer && expanded.has(layer.run_id))
          const source = sourceHref(data?.source_url ?? layer?.source_url ?? '')
          return <article key={id} className={'planning-coverage-layer'+(isActive ? ' is-active' : '')}>
            <div className="planning-coverage-layer-info">
              <div className="planning-coverage-layer-title"><span className="planning-coverage-layer-id">{id}</span><div><strong>{layerLabels[id]}</strong>{layer && <small>Bản chụp {dateText(data?.captured_at ?? layer.captured_at)} {source && <Fragment> · <a href={source} target="_blank" rel="noreferrer">Nguồn ↗</a></Fragment>}</small>}</div></div>
              {!layer ? <span className="planning-coverage-chip is-missing">Chưa nhập</span> : !entry ? <span className="planning-coverage-chip">Chờ tính</span> : entry.state === 'loading' ? <span className="planning-coverage-chip is-loading">Đang tính…</span> : entry.state === 'error' ? <span className="planning-coverage-chip is-error">Lỗi truy vấn</span> : data?.status === 'no_match' ? <span className="planning-coverage-chip is-missing">Không gặp đối tượng</span> : <span className="planning-coverage-chip is-ready">Có dữ liệu</span>}
            </div>
            {data ? <>
              <div className="planning-coverage-metrics">
                <div><span>Đối tượng giao địa giới</span><strong>{number(data.feature_count)}</strong></div>
                <div><span>{road ? 'Chiều dài hình học quy hoạch' : 'Diện tích lớp phủ hợp nhất'}</span><strong>{road ? lengthText(data.line_length_km) : areaText(data.coverage_area_km2)}</strong></div>
                {!road && <div className="planning-coverage-percent"><span>Tỷ lệ địa bàn</span><CoverageProgress value={data.coverage_pct}/></div>}
              </div>
              {data.status === 'no_match' && <p className="planning-coverage-layer-note">Không gặp đối tượng trong dữ liệu bản chụp đã nhập; không có nghĩa địa bàn không có quy hoạch pháp lý.</p>}
              {data.note && <p className="planning-coverage-layer-note">{data.note}</p>}
            </> : !layer ? <p className="planning-coverage-layer-note">Chưa có bản chụp lớp này trong kho; không thể xác định diện tích/chiều dài hoặc tỷ lệ.</p> :
              entry?.state === 'error' ? <div className="planning-coverage-error"><p role="alert">{entry.message}</p><button type="button" onClick={() => retry(layer.run_id)}>Thử lại lớp</button></div> :
              <p className="planning-coverage-layer-note">{entry?.state === 'loading' ? 'Đang tính giao hình học với toàn địa bàn. Bạn vẫn có thể sử dụng bản đồ.' : 'Sẽ tính khi đến lượt của lớp này.'}</p>}
            {layer && <div className="planning-coverage-actions">
              {isActive ? <span className="planning-coverage-active">Đang chọn trên bản đồ</span> : <button type="button" onClick={() => onSelectRun(layer.run_id)}>Chọn lớp trên bản đồ</button>}
              {data && land && <button type="button" aria-expanded={isExpanded} onClick={() => toggle(layer.run_id)}>{isExpanded ? 'Ẩn loại đất ▴' : 'Xem loại đất ▾'}</button>}
            </div>}
            {data && land && isExpanded && <LandTypeTable data={data} />}
          </article>
        })}
      </div>)}
    </div>
    <div className="planning-coverage-footnote"><strong>Cách đọc:</strong> diện tích phủ là phần giao của các hình học polygon với địa giới, đã loại phần chồng lấn trong từng lớp; tỷ lệ = diện tích phủ / diện tích địa giới GIS × 100%. Các lớp ở cấp quy hoạch khác nhau có thể phủ cùng một vùng, không cộng các lớp lại. Lớp đường 0–2 chỉ có chiều dài hình học quy hoạch, không dùng để suy ra diện tích hoặc tổng chiều dài mạng đường hiện trạng. Số liệu chỉ phản ánh bản chụp nguồn đã nhập, chưa xác nhận hiệu lực đồ án hay tình trạng sử dụng đất.</div>
  </section>
}