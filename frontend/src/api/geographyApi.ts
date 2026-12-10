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
  BoundarySet,
  GeographySummary,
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

  return window.localStorage.getItem(BOUNDARY_STORAGE_KEY)?.trim() ?? ''
}

export function setStoredBoundaryCode(boundaryCode: string): void {
  const normalizedCode = boundaryCode.trim()

  if (!normalizedCode) {
    window.localStorage.removeItem(BOUNDARY_STORAGE_KEY)
    return
  }

  window.localStorage.setItem(BOUNDARY_STORAGE_KEY, normalizedCode)
}

function apiURL(path: string, includeBoundaryCode = true): string {
  const url = new URL(`${API_BASE_URL}${path}`)
  const boundaryCode = getStoredBoundaryCode()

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

async function getData<T>(
  path: string,
  signal?: AbortSignal,
  includeBoundaryCode = true,
): Promise<T> {
  const response = await fetch(apiURL(path, includeBoundaryCode), {
    method: 'GET',
    headers: {
      Accept: 'application/json',
    },
    signal,
  })

  if (!response.ok) {
    throw new Error(await errorMessageFromResponse(response))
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
): Promise<GeographySummary> {
  return getData<GeographySummary>('/api/v1/geography/summary', signal)
}

export function listProvinces(
  signal?: AbortSignal,
): Promise<ProvinceSummary[]> {
  return getData<ProvinceSummary[]>('/api/v1/provinces', signal)
}

export function getProvinceByCode(
  provinceCode: string,
  signal?: AbortSignal,
): Promise<ProvinceDetail> {
  return getData<ProvinceDetail>(
    `/api/v1/provinces/${encodeURIComponent(provinceCode)}`,
    signal,
  )
}

export function listProvinceWards(
  provinceCode: string,
  signal?: AbortSignal,
): Promise<WardSummary[]> {
  return getData<WardSummary[]>(
    `/api/v1/provinces/${encodeURIComponent(provinceCode)}/wards`,
    signal,
  )
}

export function getProvinceWardBoundaries(
  provinceCode: string,
  signal?: AbortSignal,
): Promise<WardBoundaryFeatureCollection> {
  return getData<WardBoundaryFeatureCollection>(
    `/api/v1/provinces/${encodeURIComponent(provinceCode)}/wards/map`,
    signal,
  )
}

export function getWardByProvinceAndCode(
  provinceCode: string,
  wardCode: string,
  signal?: AbortSignal,
): Promise<WardDetail> {
  return getData<WardDetail>(
    `/api/v1/provinces/${encodeURIComponent(provinceCode)}/wards/${encodeURIComponent(wardCode)}`,
    signal,
  )
}

