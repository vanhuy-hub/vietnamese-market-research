/**
 * API client cho dữ liệu KPI của một địa phương.
 *
 * areaID lấy từ geography detail API nên đã đại diện đúng boundary set mà
 * người dùng đang xem. Endpoint này không cần gửi thêm boundary_code.
 */
import type {
  AreaIndicatorOverview,
  AvailableMarketIndicators,
  AvailableMarketYears,
  IndicatorDefinition,
  IndicatorSeriesResult,
  MarketMapLayerResult,
  MarketRankingResult,
  MarketHighlightsResult,
  MarketScreeningRequest,
  MarketScreeningResult,
} from '../types/market'

interface ApiSuccessResponse<T> {
  data: T
}

interface ApiErrorResponse {
  error?: {
    message?: string
  }
}

const API_BASE_URL = (
  import.meta.env.VITE_API_URL ||
  window.location.origin
).replace(/\/$/, '')
async function marketErrorMessage(response: Response): Promise<string> {
  try {
    const payload = (await response.json()) as ApiErrorResponse
    return payload.error?.message ?? `API trả về HTTP ${response.status}`
  } catch {
    return `API trả về HTTP ${response.status}`
  }
}

async function getMarketData<T>(
  url: URL,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch(url, {
    method: 'GET',
    headers: {
      Accept: 'application/json',
    },
    signal,
  })

  if (!response.ok) {
    throw new Error(await marketErrorMessage(response))
  }

  const payload = (await response.json()) as ApiSuccessResponse<T>
  return payload.data
}

async function postMarketData<T>(
  url: URL,
  body: unknown,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch(url, {
    method: 'POST',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/json',
    },
    body: JSON.stringify(body),
    signal,
  })

  if (!response.ok) {
    throw new Error(await marketErrorMessage(response))
  }

  const payload = (await response.json()) as ApiSuccessResponse<T>
  return payload.data
}

export async function getAreaIndicators(
  areaID: number,
  year: number,
  signal?: AbortSignal,
): Promise<AreaIndicatorOverview> {
  const url = new URL(
    `${API_BASE_URL}/api/v1/market/areas/${encodeURIComponent(String(areaID))}/indicators`,
  )
  url.searchParams.set('year', String(year))

  return getMarketData<AreaIndicatorOverview>(url, signal)
}

export function getAvailableMarketYears(
  areaID: number,
  signal?: AbortSignal,
): Promise<AvailableMarketYears> {
  const url = new URL(
    `${API_BASE_URL}/api/v1/market/areas/${encodeURIComponent(String(areaID))}/years`,
  )

  return getMarketData<AvailableMarketYears>(url, signal)
}

export function listAvailableMarketIndicators(
  areaID: number,
  domain = '',
  signal?: AbortSignal,
): Promise<AvailableMarketIndicators> {
  const url = new URL(`${API_BASE_URL}/api/v1/market/indicators`)
  url.searchParams.set('area_id', String(areaID))
  if (domain.trim()) {
    url.searchParams.set('domain', domain.trim())
  }

  return getMarketData<AvailableMarketIndicators>(url, signal)
}

export function getMarketIndicatorSeries(
  areaID: number,
  indicatorCode: string,
  fromYear: number,
  toYear: number,
  signal?: AbortSignal,
): Promise<IndicatorSeriesResult> {
  const url = new URL(
    `${API_BASE_URL}/api/v1/market/areas/${encodeURIComponent(String(areaID))}/indicators/${encodeURIComponent(indicatorCode)}/series`,
  )
  url.searchParams.set('from_year', String(fromYear))
  url.searchParams.set('to_year', String(toYear))

  return getMarketData<IndicatorSeriesResult>(url, signal)
}

export function getMarketIndicatorDefinition(
  indicatorCode: string,
  signal?: AbortSignal,
): Promise<IndicatorDefinition> {
  const url = new URL(
    `${API_BASE_URL}/api/v1/market/indicators/${encodeURIComponent(indicatorCode)}`,
  )

  return getMarketData<IndicatorDefinition>(url, signal)
}

export function getMarketMapLayer(
  indicatorCode: string,
  year: number,
  boundaryCode: string,
  signal?: AbortSignal,
): Promise<MarketMapLayerResult> {
  const url = new URL(
    `${API_BASE_URL}/api/v1/market/map-layers/${encodeURIComponent(indicatorCode)}`,
  )
  url.searchParams.set('year', String(year))
  url.searchParams.set('boundary_code', boundaryCode)

  return getMarketData<MarketMapLayerResult>(url, signal)
}

export function getMarketRankings(
  indicatorCode: string,
  year: number,
  boundaryCode: string,
  order: 'asc' | 'desc',
  limit: number,
  offset: number,
  signal?: AbortSignal,
): Promise<MarketRankingResult> {
  const url = new URL(
    `${API_BASE_URL}/api/v1/market/rankings/${encodeURIComponent(indicatorCode)}`,
  )
  url.searchParams.set('year', String(year))
  url.searchParams.set('boundary_code', boundaryCode)
  url.searchParams.set('order', order)
  url.searchParams.set('limit', String(limit))
  url.searchParams.set('offset', String(offset))

  return getMarketData<MarketRankingResult>(url, signal)
}

export function screenMarketAreas(
  request: MarketScreeningRequest,
  signal?: AbortSignal,
): Promise<MarketScreeningResult> {
  const url = new URL(`${API_BASE_URL}/api/v1/market/screenings`)
  return postMarketData<MarketScreeningResult>(url, request, signal)
}

export function getMarketAreaHighlights(
  areaID: number,
  year: number,
  signal?: AbortSignal,
): Promise<MarketHighlightsResult> {
  const url = new URL(
    `${API_BASE_URL}/api/v1/market/areas/${encodeURIComponent(String(areaID))}/highlights`,
  )
  url.searchParams.set('year', String(year))

  return getMarketData<MarketHighlightsResult>(url, signal)
}
