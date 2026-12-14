import { useLocation } from 'react-router'

const TEMPORAL_PARAMS = ['boundary', 'boundary_as_of', 'data_as_of', 'osm_snapshot'] as const
const ISO_DATE = /^\d{4}-\d{2}-\d{2}$/

export const BOUNDARY_PARAM = 'boundary'
export const OSM_SNAPSHOT_PARAM = 'osm_snapshot'

export function calendarDate(value: string | null): string | undefined {
  if (!value || !ISO_DATE.test(value) || Number(value.slice(0, 4)) < 1800
    || Number(value.slice(0, 4)) > 2200) return undefined
  const date = new Date(value + 'T00:00:00Z')
  return Number.isFinite(date.valueOf()) && date.toISOString().slice(0, 10) === value
    ? value
    : undefined
}

export function localizedDate(value: string): string {
  const iso = calendarDate(value.slice(0, 10))
  return iso ? iso.slice(8, 10) + '/' + iso.slice(5, 7) + '/' + iso.slice(0, 4) : value
}

export function withTemporalSearch(path: string, search: string): string {
  const source = new URLSearchParams(search)
  const url = new URL(path, 'https://local.invalid')
  for (const key of TEMPORAL_PARAMS) {
    const value = source.get(key)
    if (value && !url.searchParams.has(key)) url.searchParams.set(key, value)
  }
  return url.pathname + url.search + url.hash
}

export function useTemporalLink(): (path: string) => string {
  const { search } = useLocation()
  return (path) => withTemporalSearch(path, search)
}

export function readTemporalScope(search: string, fallbackBoundary = '') {
  const params = new URLSearchParams(search)
  const snapshot = params.get(OSM_SNAPSHOT_PARAM)
  const numericSnapshot = Number(snapshot)
  return {
    boundary_code: params.get(BOUNDARY_PARAM)?.trim() || fallbackBoundary || undefined,
    boundary_as_of: calendarDate(params.get('boundary_as_of')),
    data_as_of: calendarDate(snapshot ?? params.get('data_as_of')),
    snapshot_id: snapshot && /^\d+$/.test(snapshot) && Number.isSafeInteger(numericSnapshot)
      && numericSnapshot > 0 ? numericSnapshot : undefined,
  }
}
