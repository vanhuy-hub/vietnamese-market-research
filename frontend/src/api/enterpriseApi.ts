import type { EnterpriseDirectory } from '../types/enterprise'

const API_BASE_URL = (import.meta.env.VITE_API_URL || window.location.origin).replace(/\/$/, '')

export async function getEnterpriseDirectory(areaID: number, boundaryCode: string, signal?: AbortSignal): Promise<EnterpriseDirectory> {
  const url = new URL(API_BASE_URL + '/api/v1/enterprises')
  url.searchParams.set('area_id', String(areaID))
  url.searchParams.set('boundary_code', boundaryCode)
  url.searchParams.set('limit', '1000')
  const response = await fetch(url, { headers: { Accept: 'application/json' }, signal })
  if (!response.ok) throw new Error(`Không tải được doanh nghiệp (HTTP ${response.status}).`)
  const payload = await response.json() as { data: EnterpriseDirectory }
  return payload.data
}
