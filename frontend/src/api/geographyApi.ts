/**
 * API client cho tìm kiếm và hệ thống trang tỉnh -> xã/phường.
 *
 * Input: từ khóa, mã hành chính và AbortSignal từ route/component.
 * Output: dữ liệu đã được gắn type, không chứa chi tiết HTTP.
 * Luồng: tạo URL an toàn -> fetch -> đọc envelope { data } -> chuẩn hóa lỗi.
 * Logic lõi: danh sách luôn nhẹ; geometry chỉ tải ở API detail hoặc endpoint
 * FeatureCollection cấp xã dành riêng cho bản đồ hành chính.
 * Thư viện: Web Fetch API và URLSearchParams, không cần dependency HTTP khác.
 * Lưu ý: VITE_API_URL được đóng vào bundle tại thời điểm build frontend.
 */
import type {
  AdminAreaDetail,
  AreaSearchResult,
  BoundaryCoverage,
  BoundarySet,
  GeographySummary,
  OSMProjectionMetadata,
  ProvinceBoundaryFeatureCollection,
  ProvinceDetail,
  ProvinceSummary,
  WardDetail,
  WardBoundaryFeatureCollection,
  WardSummary,
} from '../types/geography'

interface ApiSuccessResponse<T> {
  data: T
}

interface ApiErrorResponse {
  error?: {
    code?: string
    message?: string
    request_id?: string
  }
}

const API_BASE_URL = (
  import.meta.env.VITE_API_URL ||
  window.location.origin
).replace(/\/$/, '')

const BOUNDARY_STORAGE_KEY = 'market-atlas-boundary-code'
export const BOUNDARY_CHANGE_EVENT = 'market-atlas-boundary-change'

export function getStoredBoundaryCode(): string {
  if (typeof window === 'undefined') {
    return ''
  }

  try {
    return window.localStorage.getItem(BOUNDARY_STORAGE_KEY)?.trim() ?? ''
  } catch {
    return ''
  }
}

export function setStoredBoundaryCode(boundaryCode: string): void {
  const normalizedCode = boundaryCode.trim()

  try {
    if (!normalizedCode) window.localStorage.removeItem(BOUNDARY_STORAGE_KEY)
    else window.localStorage.setItem(BOUNDARY_STORAGE_KEY, normalizedCode)
  } catch {
    // URL vẫn hoạt động khi trình duyệt không cho ghi localStorage.
  }
}

export function getBoundaryCodeForSearch(search: string): string {
  return new URLSearchParams(search).get('boundary')?.trim() || getStoredBoundaryCode()
}

function apiURL(path: string, includeBoundaryCode = true, explicitBoundary?: string): string {
  const url = new URL(`${API_BASE_URL}${path}`)
  const boundaryCode = explicitBoundary ?? getBoundaryCodeForSearch(window.location.search)

  if (includeBoundaryCode && boundaryCode) {
    url.searchParams.set('boundary_code', boundaryCode)
  }

  return url.toString()
}

async function errorMessageFromResponse(
  response: Response,
): Promise<string> {
  try {
    const payload = (await response.json()) as ApiErrorResponse
    return payload.error?.message ?? `API trả về HTTP ${response.status}`
  } catch {
    return `API trả về HTTP ${response.status}`
  }
}

export class GeographyRequestError extends Error {
  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }

  readonly status: number
}

async function getData<T>(
  path: string,
  signal?: AbortSignal,
  includeBoundaryCode = true,
  boundaryCode?: string,
): Promise<T> {
  const response = await fetch(apiURL(path, includeBoundaryCode, boundaryCode), {
    method: 'GET',
    headers: {
      Accept: 'application/json',
    },
    signal,
  })

  if (!response.ok) {
    throw new GeographyRequestError(await errorMessageFromResponse(response), response.status)
  }

  const payload = (await response.json()) as ApiSuccessResponse<T>
  return payload.data
}

export async function searchAdminAreas(
  query: string,
  offset: number,
  limit: number,
  signal?: AbortSignal,
): Promise<AreaSearchResult[]> {
  const searchParameters = new URLSearchParams({
    name: query,
    offset: String(offset),
    limit: String(limit),
  })

  const response = await fetch(
    apiURL(`/api/v1/areas/search?${searchParameters.toString()}`),
    {
      method: 'GET',
      headers: {
        Accept: 'application/json',
      },
      signal,
    },
  )

  if (!response.ok) {
    throw new Error(await errorMessageFromResponse(response))
  }

  const payload = (await response.json()) as ApiSuccessResponse<
    AreaSearchResult[]
  >

  return payload.data
}

export async function getAdminAreaByID(
  id: number,
  signal?: AbortSignal,
): Promise<AdminAreaDetail> {
  const response = await fetch(
    apiURL(`/api/v1/areas/${encodeURIComponent(String(id))}`),
    {
      method: 'GET',
      headers: {
        Accept: 'application/json',
      },
      signal,
    },
  )

  if (!response.ok) {
    throw new Error(await errorMessageFromResponse(response))
  }

  const payload =
    (await response.json()) as ApiSuccessResponse<AdminAreaDetail>

  return payload.data
}

export function listBoundarySets(
  signal?: AbortSignal,
): Promise<BoundarySet[]> {
  return getData<BoundarySet[]>(
    '/api/v1/boundary-sets',
    signal,
    false,
  )
}

export function getGeographySummary(
  signal?: AbortSignal,
  boundaryCode?: string,
): Promise<GeographySummary> {
  return getData<GeographySummary>('/api/v1/geography/summary', signal, true, boundaryCode)
}

export function listProvinces(
  signal?: AbortSignal,
  boundaryCode?: string,
): Promise<ProvinceSummary[]> {
  return getData<ProvinceSummary[]>('/api/v1/provinces', signal, true, boundaryCode)
}

export function getProvinceByCode(
  provinceCode: string,
  signal?: AbortSignal,
  boundaryCode?: string,
): Promise<ProvinceDetail> {
  return getData<ProvinceDetail>(
    `/api/v1/provinces/${encodeURIComponent(provinceCode)}`,
    signal,
    true,
    boundaryCode,
  )
}

export function listProvinceWards(
  provinceCode: string,
  signal?: AbortSignal,
  boundaryCode?: string,
): Promise<WardSummary[]> {
  return getData<WardSummary[]>(
    `/api/v1/provinces/${encodeURIComponent(provinceCode)}/wards`,
    signal,
    true,
    boundaryCode,
  )
}

export function getProvinceWardBoundaries(
  provinceCode: string,
  signal?: AbortSignal,
  boundaryCode?: string,
): Promise<WardBoundaryFeatureCollection> {
  return getData<WardBoundaryFeatureCollection>(
    `/api/v1/provinces/${encodeURIComponent(provinceCode)}/wards/map`,
    signal,
    true,
    boundaryCode,
  )
}

export function getWardByProvinceAndCode(
  provinceCode: string,
  wardCode: string,
  signal?: AbortSignal,
  boundaryCode?: string,
): Promise<WardDetail> {
  return getData<WardDetail>(
    `/api/v1/provinces/${encodeURIComponent(provinceCode)}/wards/${encodeURIComponent(wardCode)}`,
    signal,
    true,
    boundaryCode,
  )
}


export function getProvinceBoundaryMap(
  boundaryCode: string,
  signal?: AbortSignal,
): Promise<ProvinceBoundaryFeatureCollection> {
  const query = new URLSearchParams()
  if (boundaryCode) query.set('boundary_code', boundaryCode)
  return getData<ProvinceBoundaryFeatureCollection>(
    '/api/v1/geography/province-boundaries' + (query.size ? '?' + query.toString() : ''),
    signal,
    false,
  )
}

export function getBoundaryCoverage(
  boundaryCode: string,
  adminLevel: 1 | 3,
  signal?: AbortSignal,
): Promise<BoundaryCoverage> {
  return getData<BoundaryCoverage>(
    '/api/v1/geography/boundary-coverage?admin_level=' + String(adminLevel),
    signal,
    true,
    boundaryCode,
  )
}

export function getOSMProjection(
  boundaryCode: string,
  signal?: AbortSignal,
): Promise<OSMProjectionMetadata> {
  return getData<OSMProjectionMetadata>('/api/v1/geography/osm-projection', signal, true, boundaryCode)
}
