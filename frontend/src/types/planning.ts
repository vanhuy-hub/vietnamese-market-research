import type { FeatureCollection, Geometry } from 'geojson'

export interface PlanningSymbol { color?: number[]; outline?: { color?: number[] } }
export interface PlanningRenderer {
  type?: string
  field1?: string
  symbol?: PlanningSymbol
  defaultSymbol?: PlanningSymbol
  defaultLabel?: string
  uniqueValueInfos?: { value: string | number; label?: string; symbol?: PlanningSymbol }[]
}
export interface PlanningLayer {
  layer_id: number
  kind: string
  run_id: number
  captured_at: string
  source_url: string
  expected_count: number
  name: string | null
  renderer: PlanningRenderer | null
  fields: { name: string; alias?: string }[] | null
}
export interface PlanningFeatureProperties { object_id: number; category: string }
export interface PlanningFeatureCollection extends FeatureCollection<Geometry, PlanningFeatureProperties> {
  count: number
  truncated: boolean
  run_id: number
}
export interface PlanningFeatureDetail {
  id: number
  object_id: number
  layer_id: number
  run_id: number
  captured_at: string
  source_url: string
  properties: Record<string, unknown>
}

/** Thống kê toàn địa bàn từ geometry gốc của một bản chụp, không phụ thuộc viewport. */
export interface PlanningLandTypeCoverage {
  code: string
  label: string
  area_km2: number
  share_of_area_pct: number
  share_of_coverage_pct: number
  feature_count: number
}
export interface PlanningCoverage {
  area_id: number
  run_id: number
  layer_id: number
  captured_at: string
  source_url: string
  area_km2: number
  feature_count: number
  coverage_area_km2: number | null
  coverage_pct: number | null
  line_length_km: number | null
  land_types: PlanningLandTypeCoverage[]
  status: 'ok' | 'no_match'
  note?: string | null
}
