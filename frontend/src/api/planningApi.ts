import type { PlanningLayer, PlanningFeatureCollection, PlanningFeatureDetail, PlanningCoverage } from '../types/planning'
import type { MapBBox } from '../types/geography'

const base = (import.meta.env.VITE_API_URL || window.location.origin).replace(/\/$/, '')
function url(path: string, areaID: number, boundary: string, runID?: number) {
  const value = new URL(base + '/api/v1/planning/' + path)
  value.searchParams.set('area_id', String(areaID))
  value.searchParams.set('boundary_code', boundary)
  if (runID !== undefined) value.searchParams.set('run_id', String(runID))
  return value
}
async function get<T>(target: URL, signal?: AbortSignal): Promise<T> {
  const response = await fetch(target, { headers: { Accept: 'application/json' }, signal })
  const payload = await response.json() as { data: T; error?: { message?: string } }
  if (!response.ok) throw new Error(payload.error?.message ?? ('HTTP ' + response.status))
  return payload.data
}
export function listPlanningLayers(areaID: number, boundary: string, signal?: AbortSignal) {
  return get<PlanningLayer[]>(url('layers',areaID,boundary),signal)
}
export function listPlanningFeatures(areaID: number, boundary: string, runID: number, bbox: MapBBox, zoom: number, signal?: AbortSignal) {
  const target = url('features',areaID,boundary,runID)
  target.searchParams.set('bbox',bbox.map(value => value.toFixed(7)).join(','))
  target.searchParams.set('zoom',String(zoom))
  return get<PlanningFeatureCollection>(target,signal)
}
export function getPlanningFeature(areaID: number, boundary: string, runID: number, id: number, signal?: AbortSignal) {
  return get<PlanningFeatureDetail>(url('features/'+id,areaID,boundary,runID),signal)
}

export function getPlanningCoverage(areaID: number, boundary: string, runID: number, signal?: AbortSignal) {
  return get<PlanningCoverage>(url('coverage',areaID,boundary,runID),signal)
}