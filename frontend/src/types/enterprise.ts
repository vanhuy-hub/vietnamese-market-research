// Low-confidence placement from an unmatched/ambiguous provider candidate; never an exact address.
export const MVP_UNVERIFIED_CANDIDATE = 'mvp_unverified_candidate' as const

export interface EnterpriseLocation {
  enterprise_id: number
  location_id: number
  name: string
  tax_code: string
  industry_code: string
  industry_name: string
  industry_group: string
  enterprise_status: string
  address: string
  location_type: string
  ward_id: number
  ward_code: string
  ward_name: string
  longitude: number
  latitude: number
  location_accuracy: string
  verification_status: string
  location_source: string
  source: string
  sources?: string[]
  source_labels?: string[]
  geocoded_at: string
  production_start_year: string
  employees_raw: string
  site_area_raw: string
  website: string
}

export interface EnterpriseDirectory {
  locations: EnterpriseLocation[]
  truncated: boolean
}
