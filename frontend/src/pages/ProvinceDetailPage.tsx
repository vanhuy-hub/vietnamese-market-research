/**
 * Trang hồ sơ một tỉnh/thành phố.
 *
 * Input: ProvinceDetail, danh sách con, GeoJSON cấp xã và dữ liệu Gold.
 * Output: hồ sơ, bản đồ hành chính có thể bấm, KPI và hai bản đồ OSM chuyên đề.
 * Logic lõi: click polygon chỉ chọn vùng, nút xác nhận mới điều hướng bằng mã;
 * hạ tầng và tài nguyên dùng viewport riêng với bản đồ hành chính đầu trang.
 * Thư viện: React Router, WeMap và các component thị trường nội bộ.
 */
import { Link, useLoaderData, useNavigate } from 'react-router'
import './ProvinceDetailTabs.css'

import { AdministrativeMap } from '../components/AdministrativeMap'
import { PlanningMapSection } from '../components/PlanningMapSection'
import { MarketComparisonSection } from '../components/MarketComparisonSection'
import { MarketScreeningSection } from '../components/MarketScreeningSection'
import { MarketTrendSection } from '../components/MarketTrendSection'
import { ProvinceKpiSection } from '../components/ProvinceKpiSection'
import { AreaSpatialSections } from '../components/AreaSpatialSections'
import { EnterpriseDirectorySection } from '../components/EnterpriseDirectorySection'
import { WardList } from '../components/WardList'
import { ProvinceWardPopulationMap } from '../components/ProvinceWardPopulationMap'
import { LocalProfileTabs, ProfileEmptySection, useLocalProfileTab } from '../components/LocalProfileTabs'
import { ProvinceLegalDocuments } from '../features/legal-documents/ProvinceLegalDocuments'
import {
  fallbackProvinceVisual,
  provinceVisual,
} from '../data/provinceImages'
import type {
  ProvinceDetail,
  WardBoundaryFeatureCollection,
  WardSummary,
} from '../types/geography'
import type {
  AreaIndicatorOverview,
  MarketIndicatorSummary,
} from '../types/market'
import { wardPath } from '../utils/geographyPath'
import { provinceMergerSources, PROVINCE_MERGER_SOURCE } from '../data/provinceMergerLabels'
import { useTemporalLink } from '../utils/temporalSelection'

interface ProvinceLoaderData {
  province: ProvinceDetail
  wards: WardSummary[]
  wardBoundaries: WardBoundaryFeatureCollection
  indicatorOverview: AreaIndicatorOverview | null
  marketYears: number[]
  availableIndicators: MarketIndicatorSummary[]
}

const numberFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

export function ProvinceDetailPage() {
  const navigate = useNavigate()
  const temporalLink = useTemporalLink()
  const activeTab = useLocalProfileTab()
  const {
    province,
    wards,
    wardBoundaries,
    indicatorOverview,
    marketYears,
    availableIndicators,
  } =
    useLoaderData() as ProvinceLoaderData
  const accessToken = import.meta.env.WEMAP_ACCESS_TOKEN ?? ''
  const provinceType =
    province.admin_type === 'municipality'
      ? 'Thành phố trực thuộc trung ương'
      : 'Tỉnh'
  const visual = provinceVisual(province.name)
  const mergerSources = provinceMergerSources(province.boundary_code, province.code)
  const hasAdminCounts = province.total_children > 0
  const townshipCount = province.township_count ?? 0
  const populationIndicators = indicatorOverview?.indicators.filter(item =>
    item.code === 'population' && (!item.dimensions || Object.keys(item.dimensions).length === 0)) ?? []
  const population = populationIndicators.length === 1 ? populationIndicators[0] : null
  const populationValue = population?.unit.trim().toLocaleLowerCase('vi-VN') === 'người'
    ? new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 0 }).format(population.value)
    : population ? numberFormatter.format(population.value) : ''
  const totalChildren = hasAdminCounts
    ? numberFormatter.format(province.total_children)
    : 'Chưa có dữ liệu'

  return (
    <div className="province-profile-page">
      <nav className="breadcrumbs" aria-label="Breadcrumb">
        <Link to={temporalLink('/')}>Trang chủ</Link>
        <span>/</span>
        <Link to={temporalLink('/dia-phuong')}>Địa phương</Link>
        <span>/</span>
        <span>{province.full_name}</span>
      </nav>

      <header className="area-hero area-hero-visual">
        <div className="area-hero-copy">
          <span className="eyebrow">Hồ sơ địa phương</span>
          <h1>{province.full_name}</h1>
          <p>
            {provinceType} · {hasAdminCounts ? totalChildren + ' đơn vị hành chính cấp xã' : 'Chưa có danh mục cấp xã'}
          </p>
          {mergerSources.length > 1 && (
            <div className="province-merger-label">
              <span className="province-merger-caption">Sáp nhập từ</span>
              <strong>{mergerSources.join(' + ')}</strong>
              <a href={PROVINCE_MERGER_SOURCE} target="_blank" rel="noreferrer" title="Nghị quyết 202/2025/QH15">NQ 202/2025/QH15 ↗</a>
            </div>
          )}
          <div className="area-hero-facts" aria-label="Thông tin nhanh">
            <div>
              <span>Mã địa phương</span>
              <strong>{province.code}</strong>
            </div>
            <div>
              <span>Diện tích</span>
              <strong>
                {province.area_km2 === null
                  ? 'Chưa có dữ liệu'
                  : `${numberFormatter.format(province.area_km2)} km²`}
              </strong>
            </div>
            <div>
              <span>Đơn vị cấp xã</span>
              <strong>{totalChildren}</strong>
            </div>
          </div>
        </div>
        <div className="area-hero-image">
          <img
            src={visual.url}
            alt={`Hình ảnh ${province.full_name}`}
            referrerPolicy="no-referrer"
            onError={(event) => {
              event.currentTarget.onerror = null
              event.currentTarget.src = fallbackProvinceVisual.url
            }}
          />
          <div className="area-hero-meta">
            <span className="area-code-badge">Mã {province.code}</span>
            <span className="area-boundary-badge">{province.boundary_name}</span>
          </div>
          <small>Nguồn ảnh: {visual.sourceLabel}</small>
        </div>
      </header>

      <LocalProfileTabs active={activeTab} />

      <div className="profile-tab-content">
      {activeTab === 'hanh-chinh' && (
        <>
          <section className="area-workspace area-workspace-primary">
            <section className="map-section" aria-labelledby="province-map-title">
              <div className="panel-heading">
                <div>
                  <span className="eyebrow">Bản đồ hành chính</span>
                  <h2 id="province-map-title">Ranh giới {province.full_name}</h2>
                </div>
                <span>GeoJSON · WGS84</span>
              </div>

              <div className="map-panel map-panel-detail">
                {accessToken ? (
                  <AdministrativeMap
                    accessToken={accessToken}
                    focusedArea={province}
                    wardBoundaries={wardBoundaries}
                    onWardOpen={(ward) => {
                      void navigate(
                        temporalLink(wardPath(
                          province.code,
                          province.name,
                          ward.code,
                          ward.name,
                        )),
                      )
                    }}
                  />
                ) : (
                  <div className="map-unavailable">
                    Thiếu WEMAP_ACCESS_TOKEN nên chưa thể hiển thị bản đồ.
                  </div>
                )}
              </div>
            </section>

            <aside className="detail-panel">
              <span className="eyebrow">Thông tin hành chính</span>
              <h2>{province.full_name}</h2>
              <dl>
                <div>
                  <dt>Diện tích</dt>
                  <dd>
                    {province.area_km2 === null
                      ? 'Chưa có dữ liệu'
                      : `${numberFormatter.format(province.area_km2)} km²`}
                  </dd>
                </div>
                <div>
                  <dt>Dân số{population ? ` (${population.year})` : ''}</dt>
                  <dd>{population ? `${populationValue} ${population.unit}` : 'Chưa có dữ liệu'}</dd>
                </div>
                <div>
                  <dt>Xã</dt>
                  <dd>{hasAdminCounts ? numberFormatter.format(province.commune_count) : '—'}</dd>
                </div>
                <div>
                  <dt>Phường</dt>
                  <dd>{hasAdminCounts ? numberFormatter.format(province.ward_count) : '—'}</dd>
                </div>
                {(townshipCount > 0 || province.boundary_code === 'vn_admin_pre_2025_63') && (
                  <div>
                    <dt>Thị trấn</dt>
                    <dd>{hasAdminCounts ? numberFormatter.format(townshipCount) : '—'}</dd>
                  </div>
                )}
                <div>
                  <dt>Tổng số đơn vị cấp xã</dt>
                  <dd>{totalChildren}</dd>
                </div>
                <div>
                  <dt>Đặc khu</dt>
                  <dd>{hasAdminCounts ? numberFormatter.format(province.special_zone_count) : '—'}</dd>
                </div>
                {province.postal_code_prefix && (
                  <div>
                    <dt>Tiền tố mã bưu chính</dt>
                    <dd>{province.postal_code_prefix}</dd>
                  </div>
                )}
                <div>
                  <dt>Phiên bản địa giới</dt>
                  <dd>{province.boundary_name}</dd>
                </div>
              </dl>
              <p className="data-warning">
                Số liệu thị trường được đối chiếu theo năm và phiên bản địa giới.
                Các chỉ tiêu thiếu dữ liệu không được tự động nội suy.
              </p>
            </aside>
          </section>

          <section className="area-stat-grid" aria-label="Tổng quan hành chính">
            <article className="area-stat-card area-stat-card-blue">
              <span className="area-stat-label">Mã tỉnh, thành phố</span>
              <strong>{province.code}</strong>
              <small>{provinceType}</small>
            </article>

            <article className="area-stat-card area-stat-card-green">
              <span className="area-stat-label">Diện tích</span>
              <strong>
                {province.area_km2 === null
                  ? '—'
                  : numberFormatter.format(province.area_km2)}
              </strong>
              <small>km²</small>
            </article>

            <article className="area-stat-card area-stat-card-pink">
              <span className="area-stat-label">Đơn vị cấp xã</span>
              <strong>{totalChildren}</strong>
              <small>Tổng số xã, phường, thị trấn và đặc khu trong bộ địa giới đã chọn</small>
            </article>

            <article className="area-stat-card area-stat-card-orange">
              <span className="area-stat-label">Cơ cấu đơn vị</span>
              <strong>
                {hasAdminCounts ? [
                  province.commune_count, province.ward_count, ...(townshipCount > 0 ? [townshipCount] : []),
                ].map((count) => numberFormatter.format(count)).join(' / ') : '—'}
              </strong>
              <small>{townshipCount > 0 ? 'Xã / Phường / Thị trấn' : 'Xã / Phường'}</small>
            </article>
          </section>

          <WardList key={province.boundary_code + ':' + province.code} province={province} wards={wards} />

          <ProvinceKpiSection
            overview={indicatorOverview}
            years={marketYears}
            areaName={province.full_name}
            areaID={province.id}
            groups={['population']}
          />
          <ProvinceWardPopulationMap
            key={province.boundary_code + ':' + province.id}
            province={province}
            wards={wards}
            boundaries={wardBoundaries}
            accessToken={accessToken}
          />
        </>
      )}

      {activeTab === 'ha-tang' && (
        <AreaSpatialSections key={`${province.boundary_code}:${province.id}:ha-tang`}
          accessToken={accessToken} area={province} group="infrastructure" />
      )}

      {activeTab === 'tai-nguyen' && (
        <>
          <AreaSpatialSections key={`${province.boundary_code}:${province.id}:tai-nguyen`}
            accessToken={accessToken} area={province} group="natural_resource" />
          <ProvinceKpiSection overview={indicatorOverview} years={marketYears}
            areaName={province.full_name} areaID={province.id} groups={['climate', 'natural-resources']} />
        </>
      )}

      {activeTab === 'doanh-nghiep' && (
        <EnterpriseDirectorySection key={province.boundary_code + ':' + province.id}
          area={province} accessToken={accessToken} wards={wardBoundaries} />
      )}

      {activeTab === 'kinh-te' && (
        <>
          <ProvinceKpiSection overview={indicatorOverview} years={marketYears}
            areaName={province.full_name} areaID={province.id} groups={['economy', 'other']} />
          {province.code === '48' && province.boundary_code === 'vn_admin_2025_34' && (
            <ProvinceWardPopulationMap
              key={province.boundary_code + ':' + province.id + ':income'}
              province={province} wards={wards} boundaries={wardBoundaries}
              accessToken={accessToken} mode="income" />
          )}
        </>
      )}

      {activeTab === 'so-sanh' && (
        <>
          <MarketTrendSection key={province.id} areaID={province.id}
            areaName={province.full_name} indicators={availableIndicators} years={marketYears} />
          <MarketComparisonSection
            key={`comparison-${province.id}`}
            accessToken={accessToken}
            boundaryCode={province.boundary_code}
            focusedAreaID={province.id}
            focusedAreaName={province.full_name}
            indicators={availableIndicators}
            years={marketYears}
          />

          <MarketScreeningSection
            key={`screening-${province.id}`}
            boundaryCode={province.boundary_code}
            indicators={availableIndicators}
            years={marketYears}
          />

        </>
      )}

      {activeTab === 'quy-hoach' && (
        <PlanningMapSection key={province.boundary_code + ':' + province.id} area={province} accessToken={accessToken} />
      )}

      {activeTab === 'phap-ly' && (
        <ProvinceLegalDocuments key={province.boundary_code + ':' + province.code}
          boundaryCode={province.boundary_code} provinceCode={province.code} />
      )}

      {activeTab === 'tin-tuc' && (
        <ProfileEmptySection title="Tin tức địa phương"
          description="Chưa có nguồn tin tức được tích hợp cho địa phương này." />
      )}
      </div>
    </div>
  )
}
