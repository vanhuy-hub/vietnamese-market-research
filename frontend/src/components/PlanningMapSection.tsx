/** Bản đồ quy hoạch: chỉ lấy đối tượng thuộc lớp/bản chụp và viewport đang xem. */
import { useEffect, useMemo, useRef, useState } from 'react'
import type { FeatureCollection, Geometry } from 'geojson'
import wemapgl from 'wemap-gl-js'
import type { GeoJSONSource } from 'wemap-gl-js'
import 'wemap-gl-js/dist/wemap-gl.css'
import './PlanningMapSection.css'
import { MapSearchControl } from './MapSearchControl'
import { getPlanningFeature, listPlanningFeatures, listPlanningLayers } from '../api/planningApi'
import type { AdminAreaDetail, MapBBox } from '../types/geography'
import type { PlanningFeatureDetail, PlanningLayer, PlanningSymbol } from '../types/planning'

const layerLabels: Record<number, string> = {
  0: 'Đường quy hoạch chi tiết', 1: 'Đường quy hoạch chung', 2: 'Đường quy hoạch phân khu',
  3: 'Kiến trúc xây dựng', 4: 'Đất quy hoạch chi tiết', 5: 'Đất quy hoạch chung',
  6: 'Đất quy hoạch phân khu', 7: 'Ranh giới đồ án chi tiết', 8: 'Ranh giới đồ án phân khu',
}
const groups = [
  { name: 'Quy hoạch chung', ids: [5, 1] },
  { name: 'Quy hoạch phân khu', ids: [6, 8, 2] },
  { name: 'Quy hoạch chi tiết & kiến trúc', ids: [4, 7, 0, 3] },
]
const minZoom = (id: number) => [0,3,4].includes(id) ? 14 : [2,6].includes(id) ? 11 : [1,7].includes(id) ? 10 : 6
const FORMAT = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 2 })
const DATA = 'planning-features'
const AREA = 'planning-admin-outline'
const fill = DATA + '-fill', line = DATA + '-line', point = DATA + '-point', outline = DATA + '-selected'
const selectedPoint = DATA + '-selected-point'
const projectLine = DATA + '-project-outline'
const empty: FeatureCollection<Geometry> = { type: 'FeatureCollection', features: [] }
type MapInstance = InstanceType<typeof wemapgl.Map>
type Pick = { id: number; objectID: number; category: string }
type LegendItem = { code: string; label: string; color: string }

function color(symbol: PlanningSymbol | undefined): string {
  const components = symbol?.color?.[3] === 0 ? symbol.outline?.color : symbol?.color ?? symbol?.outline?.color
  return components && components.length >= 3
    ? '#' + components.slice(0,3).map(v => Math.max(0,Math.min(255,Math.round(v))).toString(16).padStart(2,'0')).join('')
    : '#7c8c88'
}
function legend(layer: PlanningLayer): LegendItem[] {
  const renderer = layer.renderer
  if (renderer?.type === 'uniqueValue') {
    return (renderer.uniqueValueInfos ?? []).map(info => ({
      code: String(info.value), label: info.label || String(info.value), color: color(info.symbol),
    }))
  }
  return [{ code: '', label: layerLabels[layer.layer_id] ?? layer.name ?? 'Lớp quy hoạch', color: color(renderer?.symbol) }]
}
function dateLabel(value: string) {
  const parsed = new Date(value)
  return Number.isNaN(parsed.getTime()) ? 'Không rõ ngày' : parsed.toLocaleDateString('vi-VN', { timeZone:'Asia/Ho_Chi_Minh' })
}
const fieldNames: Record<string,string> = {
  tenloaidat: 'Tên loại đất', maloaipolygon: 'Mã loại đất', maloailine: 'Mã loại đường',
  dientich: 'Diện tích (giá trị nguồn)', madoan: 'Mã đồ án', tendoan: 'Tên đồ án',
  tenphankhu: 'Tên phân khu', maphankhu: 'Mã phân khu', mota: 'Mô tả',
  quyetdinhphaply: 'Quyết định pháp lý', namqh: 'Năm quy hoạch', namraqdpl: 'Năm quyết định',
  tinhtrang: 'Tình trạng (theo nguồn)', ghichu: 'Ghi chú', chudautu: 'Chủ đầu tư',
  tangcaoxd: 'Tầng cao xây dựng', matdoxd: 'Mật độ xây dựng', chigioixd: 'Chỉ giới xây dựng',
}
function attributeRows(detail: PlanningFeatureDetail, layer: PlanningLayer) {
  const aliases = new Map((layer.fields ?? []).map(field => [field.name,field.alias]))
  return Object.entries(detail.properties).filter(([key,value]) =>
    value !== null && value !== '' && ['string','number','boolean'].includes(typeof value)
    && !/^objectid(_1)?$/i.test(key) && !/^shape[_ .]/i.test(key)
  ).map(([key,value]) => [
    fieldNames[key.toLowerCase()] || aliases.get(key) || key,
    typeof value === 'number' ? FORMAT.format(value) : String(value),
  ])
}
function resetView(map: MapInstance, area: AdminAreaDetail) {
  // Trang thành phố mở vùng đất liền, tránh fit cả phần địa giới ngoài khơi làm quá nhỏ.
  if (area.admin_level === 1) {
    map.jumpTo({ center:[108.05,15.9],zoom:9 })
  } else {
    const [west,south,east,north] = area.bbox
    map.fitBounds([[west,south],[east,north]],{ padding: 64,maxZoom:16,duration:0 })
  }
}
function MapWorkspace({ area, accessToken, layer }: { area: AdminAreaDetail; accessToken: string; layer: PlanningLayer }) {
  const container = useRef<HTMLDivElement | null>(null)
  const [map,setMap] = useState<MapInstance | null>(null)
  const [zoom,setZoom] = useState(9)
  const [status,setStatus] = useState('Đang mở bản đồ…')
  const [busy,setBusy] = useState(false)
  const [truncated,setTruncated] = useState(false)
  const [picks,setPicks] = useState<Pick[]>([])
  const [selected,setSelected] = useState<number | null>(null)
  const [detail,setDetail] = useState<PlanningFeatureDetail | null>(null)
  const [detailError,setDetailError] = useState('')
  const [refresh,setRefresh] = useState(0)
  const [legendOpen,setLegendOpen] = useState(true)
  const items = useMemo(() => legend(layer),[layer])
  const itemMap = useMemo(() => new Map(items.map(item => [item.code,item])),[items])
  const fallback = color(layer.renderer?.defaultSymbol ?? layer.renderer?.symbol)
  const boundaryStyle = layer.renderer?.type === 'simple' && layer.renderer.symbol?.color?.[3] === 0
  const categoryName = (category: string) => itemMap.get(category)?.label ?? (category || 'Chưa phân loại')
  useEffect(() => {
    if (!container.current) return
    const instance = new wemapgl.Map({
      container:container.current, accessToken, style:'wemap://osm-bright/style.json',
      center:area.center, zoom:9, minZoom:3.5,maxZoom:18,
    })
    instance.addControl(new wemapgl.NavigationControl(),'top-right')
    instance.addControl(new wemapgl.ScaleControl(),'bottom-right')
    let loaded = false
    instance.on('load',() => {
      loaded = true
      instance.addSource(AREA,{type:'geojson',data:{
        type:'Feature',properties:{},geometry:area.geometry,
      }})
      instance.addSource(DATA,{type:'geojson',data:empty})
      instance.addLayer({id:fill,type:'fill',source:DATA,filter:['==','$type','Polygon'],paint:{
        'fill-color':['get','color'],'fill-opacity':['get','opacity'],'fill-outline-color':['get','color'],
      }})
      instance.addLayer({id:line,type:'line',source:DATA,filter:['==','$type','LineString'],paint:{
        'line-color':['get','color'],'line-width':2.6,'line-opacity':0.95,
      }})
      instance.addLayer({id:point,type:'circle',source:DATA,filter:['==','$type','Point'],paint:{
        'circle-color':['get','color'],'circle-radius':6,'circle-stroke-color':'#fff','circle-stroke-width':1.5,
      }})
      instance.addLayer({id:projectLine,type:'line',source:DATA,
        filter:['all',['==',['geometry-type'],'Polygon'],['==',['get','boundary_style'],1]],paint:{
        'line-color':['get','color'],'line-width':2.5,'line-dasharray':[3,2],
      }})
      instance.addLayer({id:AREA+'-line',type:'line',source:AREA,paint:{
        'line-color':'#155a64','line-width':2.5,'line-dasharray':[4,2],
      }})
      instance.addLayer({id:outline,type:'line',source:DATA,filter:['==',['get','feature_id'],-1],paint:{
        'line-color':'#0b334c','line-width':4,
      }})
      instance.addLayer({id:selectedPoint,type:'circle',source:DATA,filter:['==',['get','feature_id'],-1],paint:{
        'circle-radius':9,'circle-color':'#0b334c','circle-stroke-color':'#fff','circle-stroke-width':2,
      }})
      resetView(instance,area)
      setMap(instance)
    })
    instance.on('error',event => {
      console.error('Planning map:',event.error)
      if (!loaded) setStatus('Không tải được bản đồ nền. Kiểm tra kết nối và WEMAP_ACCESS_TOKEN.')
    })
    instance.on('mousemove',event => {
      if (!instance.getLayer(fill)) return
      instance.getCanvas().style.cursor = instance.queryRenderedFeatures(event.point,{layers:[fill,line,point]}).length ? 'pointer' : ''
    })
    instance.on('click',event => {
      if (!instance.getLayer(fill)) return
      const result = new Map<number,Pick>()
      for (const f of instance.queryRenderedFeatures(event.point,{layers:[point,line,fill]})) {
        const id = Number(f.properties?.feature_id)
        if (!Number.isSafeInteger(id) || id<=0 || result.has(id)) continue
        result.set(id,{id,objectID:Number(f.properties?.object_id),category:String(f.properties?.category ?? '')})
      }
      const list = [...result.values()]
      setPicks(list)
      setSelected(list[0]?.id ?? null)
    })
    return () => { instance.remove() }
  },[accessToken,area])

  useEffect(() => {
    if (!map) return
    const source = map.getSource<GeoJSONSource>(DATA)
    source?.setData(empty)
    setSelected(null);setPicks([]);setTruncated(false)
    let timer: ReturnType<typeof setTimeout> | undefined
    let controller: AbortController | undefined
    const load = () => {
      if (timer) clearTimeout(timer)
      controller?.abort()
      const z = Math.max(3,Math.min(18,Math.floor(map.getZoom())))
      setZoom(z)
      if (z < minZoom(layer.layer_id)) {
        source?.setData(empty);setBusy(false);setTruncated(false)
        setStatus('Phóng to đến mức '+minZoom(layer.layer_id)+' để hiển thị lớp này.')
        return
      }
      setBusy(true)
      setTruncated(false)
      setStatus('Đang tải dữ liệu vùng bản đồ…')
      timer = setTimeout(() => {
        const bounds = map.getBounds()
        if (!bounds) {setBusy(false);return}
        const bbox: MapBBox = [bounds.getWest(),bounds.getSouth(),bounds.getEast(),bounds.getNorth()]
        const request = new AbortController()
        controller = request
        void listPlanningFeatures(area.id,area.boundary_code,layer.run_id,bbox,z,request.signal).then(result => {
          if (request.signal.aborted) return
          const data: FeatureCollection<Geometry> = {type:'FeatureCollection',features:result.features.map(feature => ({
            ...feature,
            properties:{...feature.properties, feature_id:Number(feature.id), color:itemMap.get(feature.properties.category)?.color ?? fallback, opacity:boundaryStyle ? 0.08 : 0.6, boundary_style:boundaryStyle ? 1 : 0},
          }))}
          source?.setData(data)
          setTruncated(result.truncated)
          setStatus(result.count ? FORMAT.format(result.count)+' đối tượng trong vùng xem' : 'Không có đối tượng quy hoạch trong vùng xem ở bản chụp này.')
        }).catch((error:unknown) => {
          if (request.signal.aborted) return
          source?.setData(empty);setTruncated(false)
          setStatus('Không tải được dữ liệu: '+(error instanceof Error ? error.message : 'Lỗi kết nối'))
        }).finally(() => { if (!request.signal.aborted) setBusy(false) })
      },250)
    }
    load()
    map.on('moveend',load)
    return () => { if(timer) clearTimeout(timer);controller?.abort();map.off('moveend',load) }
  },[map,area.id,area.boundary_code,layer,itemMap,fallback,boundaryStyle,refresh])

  useEffect(() => {
    if (!map) return
    map.setFilter(outline,['==',['get','feature_id'],selected ?? -1])
    map.setFilter(selectedPoint,['all',['==',['geometry-type'],'Point'],['==',['get','feature_id'], selected ?? -1]])
  },[map,selected])

  useEffect(() => {
    setDetail(null);setDetailError('')
    if (selected === null) return
    const request = new AbortController()
    void getPlanningFeature(area.id,area.boundary_code,layer.run_id,selected,request.signal).then(data => {
      if (!request.signal.aborted) setDetail(data)
    }).catch((error:unknown) => {
      if (!request.signal.aborted) setDetailError(error instanceof Error ? error.message : 'Không tải được chi tiết')
    })
    return () => request.abort()
  },[area.id,area.boundary_code,layer.run_id,selected])
  const selectedPick = picks.find(p => p.id === selected)
  return <div className="planning-workspace">
    <MapSearchControl map={map} areaID={area.id} boundaryCode={area.boundary_code} />
    <div className="planning-map-shell">
      <div ref={container} className="planning-canvas" aria-label={'Bản đồ quy hoạch '+area.full_name}/>
      <div className="planning-map-tools">
        <button type="button" onClick={() => map && resetView(map,area)}>Về địa bàn</button>
        <button type="button" onClick={() => setRefresh(n=>n+1)} disabled={busy}>Tải lại</button>
        {zoom < minZoom(layer.layer_id) && <button className="planning-primary" type="button" onClick={() => map?.setZoom(minZoom(layer.layer_id)+0.2)}>Phóng to xem lớp</button>}
      </div>
      {selectedPick && <aside className="planning-detail">
        <header><div><span className="planning-kicker">Đối tượng đang chọn</span><h3>{categoryName(selectedPick.category)}</h3></div><button type="button" aria-label="Đóng chi tiết" onClick={()=>{setSelected(null);setPicks([])}}>×</button></header>
        <small>OBJECTID {selectedPick.objectID} · {layerLabels[layer.layer_id]}</small>
        {picks.length>1 && <label>Đối tượng chồng lấn ({picks.length})<select value={selected ?? ''} onChange={event=>setSelected(Number(event.target.value))}>{picks.map(p=><option key={p.id} value={p.id}>{categoryName(p.category)} · #{p.objectID}</option>)}</select></label>}
        {detailError ? <p role="alert">{detailError}</p> : detail ? <>
          <dl>{attributeRows(detail,layer).map(([key,value],i)=><div key={key+i}><dt>{key}</dt><dd>{value}</dd></div>)}</dl>
          <a href={detail.source_url} target="_blank" rel="noreferrer">Mở lớp dữ liệu nguồn ↗</a>
          <p className="planning-note">Bản chụp {dateLabel(detail.captured_at)}. Thuộc tính theo nguồn, không xác nhận hiện trạng sử dụng đất.</p>
        </> : <p>Đang tải thông tin…</p>}
      </aside>}
      {!selectedPick && <div className="planning-map-hint">Bấm vào vùng, đường hoặc điểm quy hoạch để xem thuộc tính.</div>}
    </div>
    <div className="planning-status" role="status"><span className={busy?'planning-dot is-loading':'planning-dot'}/>{status}{truncated && <strong> · Đã giới hạn 1.000 đối tượng. Phóng to để xem đầy đủ hơn.</strong>}</div>
    <div className="planning-legend">
      <button type="button" className="planning-legend-toggle" onClick={()=>setLegendOpen(v=>!v)} aria-expanded={legendOpen}>Chú giải nguồn <span>{legendOpen?'▾':'▸'}</span></button>
      {legendOpen && <div className="planning-legend-grid">
        {items.map((item,i)=><div className="planning-legend-item" key={item.code+i}>
          <i aria-hidden="true" style={{background:item.color}}/>
          <div className="planning-legend-text"><span>{item.label}</span>{item.code && <small>{item.code}</small>}</div>
        </div>)}
        {layer.renderer?.type==='uniqueValue'&&<div className="planning-legend-item"><i aria-hidden="true" style={{background:fallback}}/><div className="planning-legend-text"><span>{layer.renderer.defaultLabel||'Mã khác / chưa phân loại'}</span></div></div>}
        <div className="planning-legend-item"><i aria-hidden="true" className="planning-boundary-swatch"/><div className="planning-legend-text"><span>Ranh giới hành chính</span></div></div>
      </div>}
    </div>
  </div>
}

export function PlanningMapSection({ area, accessToken }: { area: AdminAreaDetail; accessToken: string }) {
  const supported = area.boundary_code==='vn_admin_2025_34' && (area.admin_level===1?area.code==='48':area.parent_code==='48')
  const [layers,setLayers] = useState<PlanningLayer[] | null>(null)
  const [runID,setRunID] = useState<number | null>(null)
  const [error,setError] = useState('')
  const [retry,setRetry] = useState(0)
  useEffect(() => {
    if (!supported) return
    const request = new AbortController()
    setLayers(null);setError('')
    void listPlanningLayers(area.id,area.boundary_code,request.signal).then(data=>{
      if(request.signal.aborted)return
      setLayers(data)
      setRunID(data.find(item=>item.layer_id===5)?.run_id ?? data[0]?.run_id ?? null)
    }).catch((e:unknown)=>{if(!request.signal.aborted)setError(e instanceof Error?e.message:'Không tải được danh mục')})
    return ()=>request.abort()
  },[supported,area.id,area.boundary_code,retry])
  const active = layers?.find(item=>item.run_id===runID)
  if(!supported)return <section className="profile-empty-section"><h2>Chưa có dữ liệu quy hoạch cho địa bàn này</h2><p>Hiện kho quy hoạch chỉ tích hợp Đà Nẵng sau sáp nhập. Không dùng bản đồ quy hoạch này thay cho địa bàn hoặc thời kỳ khác.</p></section>
  return <section className="planning-section">
    <div className="planning-header"><div><span className="eyebrow">Không gian & phát triển đô thị</span><h2>Bản đồ quy hoạch {area.full_name}</h2><p>Tra cứu các lớp bản đồ thu thập từ cổng thông tin quy hoạch xây dựng Đà Nẵng.</p></div><a href="https://thongtinquyhoachxaydung.danang.gov.vn/" target="_blank" rel="noreferrer">Cổng quy hoạch ↗</a></div>
    {error ? <div className="planning-empty" role="alert">{error} <button type="button" onClick={()=>setRetry(v=>v+1)}>Thử lại</button></div> : layers===null ? <p className="planning-empty">Đang tải danh mục lớp…</p> : layers.length===0 ? <p className="planning-empty">Chưa có lớp quy hoạch được import vào database.</p> : <>
      <div className="planning-toolbar"><label>Chọn lớp quy hoạch<select value={runID ?? ''} onChange={e=>setRunID(Number(e.target.value))}>
        {groups.map(group=><optgroup key={group.name} label={group.name}>{group.ids.map(id=>{
          const item=layers.find(l=>l.layer_id===id)
          return <option key={id} value={item?.run_id??'missing-'+id} disabled={!item}>{layerLabels[id]}{!item?' (chưa import)':''}</option>
        })}</optgroup>)}
      </select></label>
      {active && <div className="planning-tiles"><div><span>Bản chụp dữ liệu</span><strong>{dateLabel(active.captured_at)}</strong></div><div><span>Số bản ghi toàn lớp (nguồn)</span><strong>{FORMAT.format(active.expected_count)}</strong></div><div><span>Mức zoom bắt đầu</span><strong>{minZoom(active.layer_id)}+</strong></div></div>}</div>
      <p className="planning-caution"><strong>Lưu ý:</strong> Đây là dữ liệu quy hoạch theo bản chụp, chưa đối chiếu hiệu lực đồ án và phạm vi phủ toàn thành phố sau sáp nhập. Không có đối tượng trên bản đồ không có nghĩa địa điểm không có quy hoạch. Đồ án giao với địa bàn được hiển thị theo hình học nguồn, có thể vượt ranh giới hành chính.</p>
      {active && (accessToken ? <MapWorkspace area={area} accessToken={accessToken} layer={active}/> : <p className="planning-empty">Thiếu WEMAP_ACCESS_TOKEN để hiển thị bản đồ.</p>)}
    </>}
  </section>
}
