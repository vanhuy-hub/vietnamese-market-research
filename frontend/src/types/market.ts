/**
 * Contract của API KPI địa phương.
 *
 * Giá trị so sánh dùng null để phân biệt "không có dữ liệu năm trước" với
 * giá trị số 0 hợp lệ. dimensions giữ các chiều chưa được promote ở Gold.
 */
export type IndicatorDimensions = Record<string, unknown> | null

export interface MarketAreaSummary {
  id: number
  code: string
  name: string
  full_name: string
  admin_level: number
  admin_type: string
  boundary_set_id: number
  boundary_code: string
  boundary_name: string
}

export interface IndicatorSource {
  dataset_id?: number | null
  name: string
  database: string
  table: string
  data_origin: 'direct' | 'harmonized' | 'derived_metric' | 'derived_score'
  crosswalk_code?: string
  aggregation_method?: string
  rule_version?: number
  source_area_count?: number
  expected_source_area_count?: number
}

export interface AreaIndicatorItem {
  id: number
  code: string
  name: string
  domain: string
  description?: string
  year: number
  value: number
  previous_value: number | null
  absolute_change: number | null
  percent_change: number | null
  unit: string
  dimensions: IndicatorDimensions
  source: IndicatorSource
  previous_source?: IndicatorSource | null
}

export interface AreaIndicatorOverview {
  area: MarketAreaSummary
  year: number
  previous_year: number
  indicators: AreaIndicatorItem[]
}

export interface AvailableMarketYears {
  area: MarketAreaSummary
  years: number[]
}

export interface MarketIndicatorSummary {
  id: number
  code: string
  name: string
  domain: string
  description?: string
  default_unit?: string
}

export interface IndicatorSeriesPoint {
  year: number
  value: number
  source: IndicatorSource
}

export interface IndicatorSeries {
  unit: string
  dimensions: IndicatorDimensions
  points: IndicatorSeriesPoint[]
}

export interface IndicatorSeriesResult {
  area: MarketAreaSummary
  indicator: MarketIndicatorSummary
  from_year: number
  to_year: number
  series: IndicatorSeries[]
}

export interface AvailableMarketIndicators {
  area: MarketAreaSummary
  domain?: string
  indicators: MarketIndicatorSummary[]
}

export interface IndicatorSourceDefinition {
  code: string
  name: string
  publisher: string
  base_url?: string
  dataset_id: number
  dataset_title: string
  source_database: string
  source_table: string
}

export interface IndicatorDefinition extends MarketIndicatorSummary {
  higher_is_better: boolean | null
  metadata: Record<string, unknown>
  sources: IndicatorSourceDefinition[]
  aggregation?: IndicatorAggregationRule | null
}

export interface IndicatorAggregationRule {
  method: string
  numerator_indicator_code?: string
  denominator_indicator_code?: string
  multiplier: number
  rule_version: number
  methodology_url?: string
  unsupported_reason?: string
}

export interface MarketBoundarySet {
  id: number
  code: string
  name: string
}

export interface MarketMapStatistics {
  area_count: number
  data_count: number
  no_data_count: number
  min: number | null
  max: number | null
}

export interface MarketMapFeatureProperties {
  area_id: number
  code: string
  name: string
  full_name: string
  value: number | null
  unit: string
  has_data: boolean
  source?: IndicatorSource
}

export interface MarketMapFeature {
  type: 'Feature'
  id: number
  geometry: GeoJSON.Geometry | null
  properties: MarketMapFeatureProperties
}

export interface MarketFeatureCollection {
  type: 'FeatureCollection'
  features: MarketMapFeature[]
}

export interface MarketMapLayerResult {
  indicator: MarketIndicatorSummary
  year: number
  boundary_set: MarketBoundarySet
  statistics: MarketMapStatistics
  layer: MarketFeatureCollection
}

export interface MarketRankingArea {
  id: number
  code: string
  name: string
  full_name: string
}

export interface MarketRankingItem {
  rank: number
  area: MarketRankingArea
  value: number
  unit: string
  source: IndicatorSource
}

export interface MarketPagination {
  limit: number
  offset: number
  total: number
  has_more: boolean
}

export interface MarketRankingResult {
  indicator: MarketIndicatorSummary
  year: number
  boundary_set: MarketBoundarySet
  order: 'asc' | 'desc'
  pagination: MarketPagination
  items: MarketRankingItem[]
}

export type ScreeningOperator = 'gte' | 'lte' | 'gt' | 'lt' | 'eq'
export type ScreeningDirection = 'asc' | 'desc'

export interface MarketScreeningCriterionRequest {
  indicator_code: string
  operator: ScreeningOperator
  value: number
}

export interface MarketScreeningRequest {
  boundary_code: string
  year: number
  criteria: MarketScreeningCriterionRequest[]
  sort: {
    indicator_code: string
    direction: ScreeningDirection
  }
  limit: number
  offset: number
}

export interface MarketScreeningCriterion {
  indicator: MarketIndicatorSummary
  operator: ScreeningOperator
  threshold: number
}

export interface MarketScreeningValue {
  indicator: MarketIndicatorSummary
  value: number
  unit: string
  operator: ScreeningOperator
  threshold: number
  source: IndicatorSource
}

export interface MarketScreeningItem {
  area: MarketRankingArea
  values: MarketScreeningValue[]
  sort_value: number
  sort_unit: string
  sort_source: IndicatorSource
}

export interface MarketScreeningResult {
  boundary_set: MarketBoundarySet
  year: number
  criteria: MarketScreeningCriterion[]
  sort: {
    indicator: MarketIndicatorSummary
    direction: ScreeningDirection
  }
  pagination: MarketPagination
  items: MarketScreeningItem[]
}

export interface MarketRelativePosition {
  direction: 'high' | 'low'
  rank: number
  compared_area_count: number
  percentile: number
}

export interface MarketHighlight {
  indicator: MarketIndicatorSummary
  value: number
  unit: string
  relative_position: MarketRelativePosition
  assessment: 'positive' | 'negative' | 'neutral'
  summary: string
  source: IndicatorSource
}

export interface MarketHighlightsResult {
  area: MarketAreaSummary
  boundary_set: MarketBoundarySet
  year: number
  highlights: MarketHighlight[]
}
