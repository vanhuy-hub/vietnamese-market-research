/**
 * Trang hồ sơ một xã/phường/đặc khu trong đúng tỉnh cha.
 *
 * Input: WardDetail do nested backend endpoint xác minh provinceCode/wardCode.
 * Output: thông tin hành chính, chỉ tiêu dân số, ranh giới và bản đồ OSM cấp xã.
 * Logic lõi: không suy diễn chỉ tiêu kinh tế từ cấp tỉnh; trường chưa có dữ liệu
 * được biểu diễn rõ để tránh gây hiểu nhầm.
 * Thư viện: React Router và MarketMap.
 */
import { Link, useLoaderData } from 'react-router'
import './ProvinceDetailTabs.css'

import { AdministrativeMap } from '../components/AdministrativeMap'
import { PlanningMapSection } from '../components/PlanningMapSection'
import { AreaSpatialSections } from '../components/AreaSpatialSections'
import { EnterpriseDirectorySection } from '../components/EnterpriseDirectorySection'
import { WardMarketRankingSection } from '../components/WardMarketRankingSection'
import { LocalProfileTabs, ProfileEmptySection, useLocalProfileTab } from '../components/LocalProfileTabs'
import { ProvinceKpiSection } from '../components/ProvinceKpiSection'
import { MarketTrendSection } from '../components/MarketTrendSection'
import type { AreaIndicatorOverview, MarketIndicatorSummary } from '../types/market'
import type { AdminAreaDetail, WardDetail } from '../types/geography'
import { provincePath } from '../utils/geographyPath'
import { useTemporalLink } from '../utils/temporalSelection'

interface WardLoaderData {
  ward: WardDetail
  indicatorOverview: AreaIndicatorOverview | null
  marketYears: number[]
  availableIndicators: MarketIndicatorSummary[]
  marketError: boolean
}

const numberFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})
const populationFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 0,
})

export function WardDetailPage() {
  const { ward, indicatorOverview, marketYears, availableIndicators, marketError } = useLoaderData() as WardLoaderData
  const temporalLink = useTemporalLink()
  const activeTab = useLocalProfileTab()
  const mappedWard: AdminAreaDetail | null = ward.geometry
    ? { ...ward, geometry: ward.geometry }
    : null
  const accessToken = import.meta.env.WEMAP_ACCESS_TOKEN ?? ''
  const parentCode = ward.parent_code ?? ''
  const parentName = ward.parent_name ?? 'Địa phương cấp tỉnh'
  const snapshot = ward.population_snapshot
  const population = snapshot?.population == null
    ? null
    : populationFormatter.format(snapshot.population)
  const density = snapshot?.density_per_km2 == null
    ? null
    : numberFormatter.format(snapshot.density_per_km2)
  const snapshotLabel = snapshot?.snapshot_year == null
    ? 'Bản chụp dữ liệu'
    : `Bản chụp ${snapshot.snapshot_year}`

  return (
    <>
      <nav className="breadcrumbs" aria-label="Breadcrumb">
        <Link to={temporalLink("/")}>Trang chủ</Link>
        <span>/</span>
        <Link to={temporalLink("/dia-phuong")}>Địa phương</Link>
        <span>/</span>
        {parentCode ? (
          <Link to={temporalLink(provincePath(parentCode, parentName))}>{parentName}</Link>
        ) : (
          <span>{parentName}</span>
        )}
        <span>/</span>
        <span>{ward.full_name}</span>
      </nav>

      <header className="area-hero">
        <div className="area-hero-copy">
          <span className="eyebrow">Hồ sơ địa phương</span>
          <h1>{ward.full_name}</h1>
          <p>Trực thuộc {parentName}</p>
        </div>
        <div className="area-hero-meta">
          <span className="area-code-badge">Mã {ward.code}</span>
          <span className="area-boundary-badge">{ward.boundary_name}</span>
        </div>
      </header>

      <LocalProfileTabs active={activeTab} />
      <div className="profile-tab-content">
      {activeTab === 'hanh-chinh' && (
        <>
      <section className="area-stat-grid" aria-label="Tổng quan hành chính">
        <article className="area-stat-card area-stat-card-blue">
          <span className="area-stat-label">Mã hành chính</span>
          <strong>{ward.code}</strong>
          <small>{ward.full_name}</small>
        </article>

        <article className="area-stat-card area-stat-card-green">
          <span className="area-stat-label">Dân số</span>
          <strong className={population === null ? 'area-stat-text' : undefined}>
            {population ?? 'Chưa có dữ liệu'}
          </strong>
          <small>{population === null ? (snapshot ? snapshotLabel : 'Số liệu cấp xã') : `người · ${snapshotLabel}`}</small>
        </article>

        <article className="area-stat-card area-stat-card-pink">
          <span className="area-stat-label">Diện tích</span>
          <strong>
            {ward.area_km2 === null
              ? '—'
              : numberFormatter.format(ward.area_km2)}
          </strong>
          <small>km²</small>
        </article>

        <article className="area-stat-card area-stat-card-orange">
          <span className="area-stat-label">Mật độ dân số</span>
          <strong className={density === null ? 'area-stat-text' : undefined}>
            {density ?? 'Chưa có dữ liệu'}
          </strong>
          <small>{density === null ? (snapshot ? snapshotLabel : 'Số liệu cấp xã') : `người/km² · ${snapshotLabel}`}</small>
        </article>
      </section>

      <section className="area-workspace">
        <section className="map-section" aria-labelledby="ward-map-title">
          <div className="panel-heading">
            <div>
              <span className="eyebrow">Bản đồ hành chính</span>
              <h2 id="ward-map-title">Ranh giới {ward.full_name}</h2>
            </div>
            <span>GeoJSON · WGS84</span>
          </div>

          <div className="map-panel map-panel-detail">
            {!mappedWard ? (
              <div className="map-unavailable">
                Chưa có dữ liệu hình học của {ward.full_name} trong địa giới {ward.boundary_name}.
              </div>
            ) : accessToken ? (
              <AdministrativeMap accessToken={accessToken} focusedArea={mappedWard} />
            ) : (
              <div className="map-unavailable">
                Thiếu WEMAP_ACCESS_TOKEN nên chưa thể hiển thị bản đồ.
              </div>
            )}
          </div>
        </section>

        <aside className="detail-panel">
          <span className="eyebrow">Thông tin hành chính</span>
          <h2>{ward.full_name}</h2>
          <dl>
            <div>
              <dt>Mã hành chính</dt>
              <dd>{ward.code}</dd>
            </div>
            <div>
              <dt>Trực thuộc</dt>
              <dd>{parentName}</dd>
            </div>
            <div>
              <dt>Diện tích</dt>
              <dd>
                {ward.area_km2 === null
                  ? 'Chưa có dữ liệu'
                  : `${numberFormatter.format(ward.area_km2)} km²`}
              </dd>
            </div>
            <div>
              <dt>Dân số</dt>
              <dd>{population === null ? 'Chưa có dữ liệu' : `${population} người`}</dd>
            </div>
            <div>
              <dt>Mật độ dân số</dt>
              <dd>{density === null ? 'Chưa có dữ liệu' : `${density} người/km²`}</dd>
            </div>
            {ward.postal_code && (
              <div>
                <dt>Mã bưu chính</dt>
                <dd>{ward.postal_code}</dd>
              </div>
            )}
            {mappedWard && (
              <div>
                <dt>Tọa độ đại diện</dt>
                <dd>
                  {mappedWard.center[0].toFixed(6)}, {mappedWard.center[1].toFixed(6)}
                </dd>
              </div>
            )}
          </dl>
          {snapshot && (
            <p>
              <a href="https://bando.danang.gov.vn/" target="_blank" rel="noreferrer">
                Nguồn dân số: Bản đồ Đà Nẵng
              </a>
              <br />
              {snapshotLabel} · Chưa rõ kỳ thống kê
            </p>
          )}
          <p className="data-warning">
            Dữ liệu bản đồ và số liệu thống kê là hai nguồn riêng. Không dùng số liệu
            cấp tỉnh thay cho số liệu của địa phương này.
          </p>
        </aside>
      </section>

        </>
      )}

      {(activeTab === 'ha-tang' || activeTab === 'tai-nguyen') && (
        <>
          {mappedWard ? (
            <AreaSpatialSections key={`${ward.boundary_code}:${ward.id}:${activeTab}`}
              accessToken={accessToken} area={mappedWard}
              group={activeTab === 'ha-tang' ? 'infrastructure' : 'natural_resource'} />
          ) : (
            <ProfileEmptySection title="Chưa có ranh giới bản đồ"
              description="Chưa có dữ liệu hình học trong bộ địa giới đang chọn. Không dùng địa giới khác thay thế." />
          )}
          {activeTab === 'tai-nguyen' && (marketError
            ? <p className="spatial-sections-error">Không tải được chỉ tiêu cấp xã. Hãy thử lại sau.</p>
            : <ProvinceKpiSection overview={indicatorOverview} years={marketYears}
                areaName={ward.full_name} areaID={ward.id} groups={['climate','natural-resources']} />)}
        </>
      )}

      {activeTab === 'doanh-nghiep' && (
        <EnterpriseDirectorySection key={ward.boundary_code + ':' + ward.id} area={ward} accessToken={accessToken} />
      )}

      {activeTab === 'kinh-te' && (marketError
        ? <ProfileEmptySection title="Không tải được chỉ tiêu" description="Hãy thử lại sau. Không sử dụng số liệu cấp tỉnh thay cho cấp xã." />
        : <>
            <ProvinceKpiSection overview={indicatorOverview} years={marketYears}
              areaName={ward.full_name} areaID={ward.id} groups={['economy','other']} />
            {parentCode === '48' && ward.boundary_code === 'vn_admin_2025_34' &&
              indicatorOverview?.year === 2026 &&
              !indicatorOverview.indicators.some(indicator => indicator.code === 'income_per_capita_annual') && (
                <ProfileEmptySection title="Chưa có thu nhập bình quân đầu người năm 2026"
                  description="Kho dữ liệu chưa có chỉ tiêu thu nhập của địa bàn này theo kỳ đang xem. Không dùng số liệu của xã/phường khác hoặc số liệu GRDP thay thế." />
              )}
          </>
      )}

      {activeTab === 'so-sanh' && (
        <>
          {marketYears.length > 0 && <MarketTrendSection key={ward.id} areaID={ward.id}
            areaName={ward.full_name} indicators={availableIndicators} years={marketYears} />}
          {parentCode
            ? <WardMarketRankingSection key={`${ward.boundary_code}:${ward.id}`} ward={ward} accessToken={accessToken} />
            : <ProfileEmptySection title="Chưa có dữ liệu so sánh" description="Chưa xác định được địa phương cấp tỉnh." />}
        </>
      )}

      {activeTab === 'quy-hoach' && (mappedWard
        ? <PlanningMapSection key={ward.boundary_code + ':' + ward.id} area={mappedWard} accessToken={accessToken} />
        : <ProfileEmptySection title="Chưa có ranh giới" description="Chưa có dữ liệu hình học cho địa bàn này." />
      )}

      {activeTab === 'phap-ly' && (
        <section className="profile-empty-section">
          <span className="eyebrow">Pháp lý</span>
          <h2>Văn bản liên quan địa phương</h2>
          <p>Danh mục văn bản hiện được cung cấp ở cấp tỉnh/thành phố. Không suy diễn văn bản cấp tỉnh áp dụng cho mọi trường hợp tại xã/phường.</p>
          {parentCode && <Link className="text-link" to={temporalLink(provincePath(parentCode,parentName) + '?tab=phap-ly')}>Xem văn bản của {parentName} ↗</Link>}
        </section>
      )}

      {activeTab === 'tin-tuc' && (
        <ProfileEmptySection title="Tin tức địa phương" description="Chưa có nguồn tin tức được tích hợp cho xã/phường này." />
      )}
      </div>
    </>
  )
}
