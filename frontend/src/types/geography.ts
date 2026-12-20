/**
 * Contract dữ liệu địa lý dùng chung giữa API, route loader và UI.
 *
 * Input: JSON từ geography API của backend.
 * Output: kiểu TypeScript cho search, danh sách tỉnh/xã và bản đồ chi tiết.
 * Logic lõi: dữ liệu danh sách không mang geometry; detail tải polygon đơn,
 * còn WardBoundaryFeatureCollection chỉ phục vụ lớp bản đồ cấp xã.
 * Thư viện: chỉ dùng type Polygon/MultiPolygon từ geojson.
 */
import type {
  Feature,
  FeatureCollection,
  MultiPolygon,
  Polygon,
} from 'geojson'

export type MapCenter = [longitude: number, latitude: number]

export interface BoundarySet {
  id: number
  code: string
  name: string
  source_name: string
  source_url?: string
  effective_from?: string
  effective_to?: string
  srid: number
  is_active: boolean
  province_count: number
  child_area_count: number
  total_area_count: number
}

export interface BoundaryCoverage {
  boundary_code: string
  admin_level: number
  area_count: number
  polygon_count: number
  osm_linked_area_count: number
}

export interface OSMProjectionMetadata {
  boundary_code: string
  available: boolean
  observed_at?: string
  source_snapshot?: string
  linked_admin_levels?: number[]
  province_link_count: number
  ward_link_count: number
}

export type MapBBox = [
  minLongitude: number,
  minLatitude: number,
  maxLongitude: number,
  maxLatitude: number,
]

export interface AreaSearchResult {
  id: number
  code: string
  name: string
  full_name: string
  admin_level: number
  admin_type: string
  parent_id?: number
  parent_code?: string
  parent_name?: string
}

export interface AdminAreaDetail extends AreaSearchResult {
  boundary_set_id: number
  boundary_code: string
  boundary_name: string
  center: MapCenter
  bbox: MapBBox
  geometry: Polygon | MultiPolygon
}

export interface GeographySummary {
  province_count: number
  commune_count: number
  ward_count: number
  special_zone_count: number
  total_area_count: number
}

export interface ProvinceSummary extends AreaSearchResult {
  area_km2: number | null
  postal_code_prefix?: string
  commune_count: number
  ward_count: number
  township_count?: number
  special_zone_count: number
  total_children: number
}

export interface ProvinceDetail extends AdminAreaDetail {
  area_km2: number | null
  postal_code_prefix?: string
  commune_count: number
  ward_count: number
  township_count?: number
  special_zone_count: number
  total_children: number
}

export interface WardComparisonMetric {
  metric_key: string
  metric_name: string
  unit: string
  period_key: string
  period_label: string
  source_name: string
  value: number | null
}

export interface WardSummary extends AreaSearchResult {
  area_km2: number | null
  postal_code?: string
  comparison_metrics?: WardComparisonMetric[]
}

export interface WardDetail extends Omit<AdminAreaDetail, 'geometry'> {
  geometry: AdminAreaDetail['geometry'] | null
  area_km2: number | null
  postal_code?: string
  population_snapshot?: {
    population: number | null
    density_per_km2: number | null
    snapshot_year: number | null
  } | null
}

export interface WardBoundaryProperties {
  code: string
  name: string
  full_name: string
  admin_type: string
}

export type WardBoundaryFeature = Feature<
  Polygon | MultiPolygon,
  WardBoundaryProperties
> & {
  id: number
}

export interface WardBoundaryFeatureCollection
  extends FeatureCollection<Polygon | MultiPolygon, WardBoundaryProperties> {
  features: WardBoundaryFeature[]
}

export interface ProvinceBoundaryProperties {
  code: string
  name: string
  full_name: string
  admin_type: string
}

export type ProvinceBoundaryFeatureCollection = FeatureCollection<
  Polygon | MultiPolygon,
  ProvinceBoundaryProperties
>
