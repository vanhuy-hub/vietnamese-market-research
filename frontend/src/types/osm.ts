/** Contract các lớp OpenStreetMap chọn lọc do backend trả về. */
import type { Feature, FeatureCollection, Geometry } from 'geojson'

export type OSMFeatureType =
  | 'major_road'
  | 'local_road'
  | 'alley'
  | 'service_road'
  | 'path'
  | 'railway'
  | 'railway_station'
  | 'airport'
  | 'port'
  | 'industrial_area'
  | 'hospital'
  | 'university'
  | 'education'
  | 'waterway'
  | 'water_body'
  | 'wetland'
  | 'spring_waterfall'
  | 'cave'
  | 'peak'
  | 'beach'
  | 'protected_area'
  | 'mineral_site'

export type OSMLayerGroup = 'infrastructure' | 'natural_resource'
export type OSMMeasurement = 'count' | 'length_km' | 'area_km2' | 'count_area'

export interface OSMLayerDefinition {
  code: OSMFeatureType
  group: OSMLayerGroup
  name: string
  geometry: 'point' | 'line' | 'polygon' | 'mixed'
  measurement: OSMMeasurement
  color: string
  minimum_zoom: number
  default_visible: boolean
}

export interface OSMFeatureProperties {
  feature_type: OSMFeatureType
  subtype?: string
  name?: string
  osm_type: 'n' | 'w' | 'r'
  osm_id: number
}

export type OSMMapFeature = Feature<Geometry, OSMFeatureProperties> & {
  id: number
}

export interface OSMFeatureCollectionMeta {
  count: number
  truncated: boolean
  source_snapshot?: string
  visible_types: OSMFeatureType[]
  attribution: string
}

export interface OSMFeatureCollectionResult
  extends FeatureCollection<Geometry, OSMFeatureProperties> {
  features: OSMMapFeature[]
  meta: OSMFeatureCollectionMeta
}

export interface OSMFeatureDetail {
  id: number
  osm_type: 'n' | 'w' | 'r'
  osm_id: number
  feature_type: OSMFeatureType
  subtype?: string
  name?: string
  tags: Record<string, string>
  geometry: Geometry
  source_snapshot: string
  osm_url: string
}

export interface OSMSummaryItem {
  feature_type: OSMFeatureType
  feature_count: number
  length_km?: number
  area_km2?: number
}

export interface OSMSummary {
  area_id: number
  area_code: string
  area_name: string
  admin_level: number
  items: OSMSummaryItem[]
  source_snapshot?: string
  attribution: string
}

export interface ListOSMFeaturesInput {
  bbox: [number, number, number, number]
  zoom: number
  types: OSMFeatureType[]
  areaID?: number
  boundaryCode?: string
  limit?: number
}
