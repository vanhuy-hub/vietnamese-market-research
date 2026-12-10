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

import { AdministrativeMap } from '../components/AdministrativeMap'
import { MarketComparisonSection } from '../components/MarketComparisonSection'
import { MarketScreeningSection } from '../components/MarketScreeningSection'
import { MarketTrendSection } from '../components/MarketTrendSection'
import { ProvinceKpiSection } from '../components/ProvinceKpiSection'
import { ProvinceSpatialSections } from '../components/ProvinceSpatialSections'
import { WardList } from '../components/WardList'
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

  return (
    <div className="province-profile-page">
      <nav className="breadcrumbs" aria-label="Breadcrumb">
        <Link to="/">Trang chủ</Link>
        <span>/</span>
        <Link to="/dia-phuong">Địa phương</Link>
        <span>/</span>
        <span>{province.full_name}</span>
      </nav>

      <header className="area-hero area-hero-visual">
        <div className="area-hero-copy">
          <span className="eyebrow">Hồ sơ địa phương</span>
          <h1>{province.full_name}</h1>
          <p>
            {provinceType} · {province.total_children} đơn vị hành chính cấp xã
          </p>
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
              <strong>{province.total_children}</strong>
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
                    wardPath(
                      province.code,
                      province.name,
                      ward.code,
                      ward.name,
                    ),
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
              <dt>Xã</dt>
              <dd>{province.commune_count}</dd>
            </div>
            <div>
              <dt>Phường</dt>
              <dd>{province.ward_count}</dd>
            </div>
            <div>
              <dt>Đặc khu</dt>
              <dd>{province.special_zone_count}</dd>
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
          <strong>{province.total_children}</strong>
          <small>Tổng số xã, phường, đặc khu</small>
        </article>

        <article className="area-stat-card area-stat-card-orange">
          <span className="area-stat-label">Cơ cấu đơn vị</span>
          <strong>
            {province.commune_count} / {province.ward_count}
          </strong>
          <small>Xã / Phường</small>
        </article>
      </section>

      <ProvinceSpatialSections
        accessToken={accessToken}
        province={province}
      />

      <ProvinceKpiSection
        overview={indicatorOverview}
        years={marketYears}
        areaName={province.full_name}
        areaID={province.id}
      />

      <MarketTrendSection
        key={province.id}
        areaID={province.id}
        areaName={province.full_name}
        indicators={availableIndicators}
        years={marketYears}
      />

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

      <WardList province={province} wards={wards} />
    </div>
  )
}
