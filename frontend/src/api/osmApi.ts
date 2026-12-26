/** Client HTTP cho lớp phủ OpenStreetMap theo viewport bản đồ. */
import type {
  ListOSMFeaturesInput,
  OSMFeatureCollectionResult,
  OSMFeatureDetail,
  OSMLayerDefinition,
  OSMSummary,
} from '../types/osm'

interface ApiSuccessResponse<T> {
  data: T
}

interface ApiErrorResponse {
  error?: { message?: string }
}

const API_BASE_URL = (
  import.meta.env.VITE_API_URL || window.location.origin
).replace(/\/$/, '')

async function getData<T>(url: URL, signal?: AbortSignal): Promise<T> {
  const response = await fetch(url, {
    headers: { Accept: 'application/json' },
    signal,
  })
  if (!response.ok) {
    let message = `API trả về HTTP ${response.status}`
    try {
      const payload = (await response.json()) as ApiErrorResponse
      message = payload.error?.message ?? message
    } catch {
      // Phản hồi không phải JSON: giữ thông báo HTTP ổn định.
    }
    throw new Error(message)
  }
  const payload = (await response.json()) as ApiSuccessResponse<T>
  return payload.data
}

export function listOSMLayers(signal?: AbortSignal): Promise<OSMLayerDefinition[]> {
  return getData<OSMLayerDefinition[]>(
    new URL(`${API_BASE_URL}/api/v1/osm/layers`),
    signal,
  )
}

export function listOSMFeatures(
  input: ListOSMFeaturesInput,
  signal?: AbortSignal,
): Promise<OSMFeatureCollectionResult> {
  const url = new URL(`${API_BASE_URL}/api/v1/osm/features`)
  url.searchParams.set('bbox', input.bbox.join(','))
  url.searchParams.set('zoom', String(Math.max(3, Math.min(18, Math.floor(input.zoom)))))
  url.searchParams.set('types', input.types.join(','))
  url.searchParams.set('limit', String(input.limit ?? 2000))
  if (input.areaID) url.searchParams.set('area_id', String(input.areaID))
  if (input.boundaryCode) url.searchParams.set('boundary_code', input.boundaryCode)
  return getData<OSMFeatureCollectionResult>(url, signal)
}

export function getOSMFeature(
  featureID: number,
  signal?: AbortSignal,
): Promise<OSMFeatureDetail> {
  return getData<OSMFeatureDetail>(
    new URL(`${API_BASE_URL}/api/v1/osm/features/${encodeURIComponent(String(featureID))}`),
    signal,
  )
}

export function getOSMSummary(
  areaID: number,
  boundaryCode: string,
  signal?: AbortSignal,
): Promise<OSMSummary> {
  const url = new URL(`${API_BASE_URL}/api/v1/osm/summary`)
  url.searchParams.set('area_id', String(areaID))
  url.searchParams.set('boundary_code', boundaryCode)
  return getData<OSMSummary>(url, signal)
}

export interface ArchivedOSMSnapshot {
  id: number
  observed_at: string
  source_name: string
}

export function listArchivedOSMSnapshots(
  boundaryCode: string,
  signal?: AbortSignal,
): Promise<ArchivedOSMSnapshot[]> {
  const url = new URL(API_BASE_URL + '/api/v1/geography/osm-snapshots')
  if (boundaryCode) url.searchParams.set('boundary_code', boundaryCode)
  return getData<ArchivedOSMSnapshot[]>(url, signal)
}
