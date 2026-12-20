/**
 * Trang hồ sơ một xã/phường/đặc khu trong đúng tỉnh cha.
 *
 * Input: WardDetail do nested backend endpoint xác minh provinceCode/wardCode.
 * Output: thông tin hành chính, chỉ tiêu dân số, ranh giới và bản đồ OSM cấp xã.
 * Logic lõi: không suy diễn chỉ tiêu kinh tế từ cấp tỉnh; trường chưa có dữ liệu
 * được biểu diễn rõ để tránh gây hiểu nhầm.
 * Thư viện: React Router và MarketMap.
 */
import { Link, useLoaderData, useSearchParams } from 'react-router'
import './ProvinceDetailTabs.css'

import { AdministrativeMap } from '../components/AdministrativeMap'
import { AreaSpatialSections } from '../components/AreaSpatialSections'
import { EnterpriseDirectorySection } from '../components/EnterpriseDirectorySection'
import { WardMarketRankingSection } from '../components/WardMarketRankingSection'
import type { AdminAreaDetail, WardDetail } from '../types/geography'
import { provincePath } from '../utils/geographyPath'
import { useTemporalLink } from '../utils/temporalSelection'

interface WardLoaderData {
  ward: WardDetail
}

const numberFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})
const populationFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 0,
})

export function WardDetailPage() {
  const { ward } = useLoaderData() as WardLoaderData
  const temporalLink = useTemporalLink()
  const [search] = useSearchParams()
  const isEnterpriseTab = search.get('tab') === 'doanh-nghiep'
  const profileTab = (enterprise: boolean) => {
    const target = new URLSearchParams(search)
    if (enterprise) target.set('tab', 'doanh-nghiep')
    else target.delete('tab')
    return { search: target.toString() }
  }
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

      <nav className="province-profile-tabs" aria-label="Các mục trong hồ sơ xã/phường">
        <Link to={profileTab(false)} aria-current={!isEnterpriseTab ? 'page' : undefined}>Tổng quan</Link>
        <Link to={profileTab(true)} aria-current={isEnterpriseTab ? 'page' : undefined}>Doanh nghiệp</Link>
      </nav>

      {isEnterpriseTab ? (
        <EnterpriseDirectorySection key={ward.boundary_code + ':' + ward.id} area={ward} accessToken={accessToken} />
      ) : (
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

      {parentCode && (
        <WardMarketRankingSection key={`${ward.boundary_code}:${ward.id}`} ward={ward} accessToken={accessToken} />
      )}

      {mappedWard ? (
        <AreaSpatialSections
          key={`${ward.boundary_code}:${ward.id}`}
          accessToken={accessToken}
          area={mappedWard}
        />
      ) : (
        <p className="spatial-sections-loading">
          Chưa thể gắn lớp bản đồ OpenStreetMap với địa phương này vì chưa có dữ liệu hình học
          trong bộ địa giới đã chọn. Không dùng ranh giới của bộ địa giới khác thay thế.
        </p>
      )}
        </>
      )}
    </>
  )
}
