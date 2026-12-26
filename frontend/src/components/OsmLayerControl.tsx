import type {
  OSMLayerDefinition,
  OSMFeatureType,
  OSMLayerGroup,
  OSMSummary,
  OSMSummaryItem,
} from '../types/osm'

interface OsmLayerControlProps {
  layers: OSMLayerDefinition[]
  activeTypes: Set<OSMFeatureType>
  summary: OSMSummary | null
  zoom: number
  loading: boolean
  error: string | null
  truncated: boolean
  onToggle: (type: OSMFeatureType) => void
  onToggleGroup: (types: OSMFeatureType[], enabled: boolean) => void
  groups?: OSMLayerGroup[]
}

const GROUPS: Array<{ code: OSMLayerGroup; name: string }> = [
  { code: 'infrastructure', name: 'Hạ tầng và tiện ích' },
  { code: 'natural_resource', name: 'Tài nguyên và tự nhiên' },
]

function formatMetric(layer: OSMLayerDefinition, item?: OSMSummaryItem): string {
  if (!item || item.feature_count <= 0) return 'Chưa ghi nhận'
  const number = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 2 })
  if (layer.measurement === 'length_km') {
    return item.length_km == null
      ? `${number.format(item.feature_count)} đoạn OSM`
      : `${number.format(item.length_km)} km`
  }
  if (layer.measurement === 'area_km2') {
    return `${number.format(item.area_km2 ?? 0)} km²`
  }
  if (layer.measurement === 'count_area') {
    const area = item.area_km2 ?? 0
    return area > 0
      ? `${number.format(item.feature_count)} · ${number.format(area)} km²`
      : number.format(item.feature_count)
  }
  return number.format(item.feature_count)
}

export function OsmLayerControl({
  layers,
  activeTypes,
  summary,
  zoom,
  loading,
  error,
  truncated,
  onToggle,
  onToggleGroup,
  groups,
}: OsmLayerControlProps) {
  const summaryByType = new Map(
    summary?.items.map((item) => [item.feature_type, item]) ?? [],
  )

  return (
    <aside className="osm-layer-control" aria-label="Các lớp dữ liệu OpenStreetMap">
      <div className="osm-layer-control-heading">
        <strong>Dữ liệu OpenStreetMap</strong>
        <span>{loading ? 'Đang tải…' : `Zoom ${zoom.toFixed(1)}`}</span>
      </div>
      {GROUPS.filter((group) => !groups || groups.includes(group.code)).map((group) => {
        const groupLayers = layers.filter((layer) => layer.group === group.code)
        const groupTypes = groupLayers.map((layer) => layer.code)
        const allActive = groupTypes.length > 0 && groupTypes.every((type) => activeTypes.has(type))
        return (
          <section className="osm-layer-group" key={group.code}>
            <div className="osm-layer-group-heading">
              <strong>{group.name}</strong>
              <button
                type="button"
                onClick={() => onToggleGroup(groupTypes, !allActive)}
              >
                {allActive ? 'Tắt tất cả' : 'Bật tất cả'}
              </button>
            </div>
            <div className="osm-layer-options">
              {groupLayers.map((layer) => {
                const unavailable = zoom < layer.minimum_zoom
                return (
                  <label key={layer.code} className={unavailable ? 'is-unavailable' : ''}>
                    <input
                      type="checkbox"
                      checked={activeTypes.has(layer.code)}
                      onChange={() => onToggle(layer.code)}
                    />
                    <i style={{ backgroundColor: layer.color }} />
                    <span>{layer.name}</span>
                    <small>
                      {unavailable
                        ? `z${layer.minimum_zoom}+`
                        : summary ? formatMetric(layer, summaryByType.get(layer.code)) : 'Theo vùng xem'}
                    </small>
                  </label>
                )
              })}
            </div>
          </section>
        )
      })}
      {truncated && <p className="osm-layer-notice">Đang hiển thị giới hạn; hãy phóng to bản đồ.</p>}
      {error && <p className="osm-layer-error">{error}</p>}
      <a href="https://www.openstreetmap.org/copyright" target="_blank" rel="noreferrer">
        © OpenStreetMap contributors
      </a>
    </aside>
  )
}
