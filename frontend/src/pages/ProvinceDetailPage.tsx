/**
 * Trang hồ sơ một tỉnh/thành phố.
 *
 * Input: ProvinceDetail và WardSummary[] từ route loader.
 * Output: breadcrumb, thông tin hành chính, polygon trên WeMap và danh sách con.
 * Logic lõi: route loader tải detail và children song song; geometry chỉ xuất
 * hiện trong detail để danh sách xã/phường vẫn nhẹ.
 * Thư viện: React Router loader data/Link và MarketMap hiện có.
 */
import { Link, useLoaderData } from 'react-router'

import { MarketMap } from '../components/MarketMap'
import { WardList } from '../components/WardList'
import type { ProvinceDetail, WardSummary } from '../types/geography'

interface ProvinceLoaderData {
  province: ProvinceDetail
  wards: WardSummary[]
}

const numberFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

export function ProvinceDetailPage() {
  const { province, wards } = useLoaderData() as ProvinceLoaderData
  const accessToken = import.meta.env.WEMAP_ACCESS_TOKEN ?? ''
  const provinceType =
    province.admin_type === 'municipality'
      ? 'Thành phố trực thuộc trung ương'
      : 'Tỉnh'

  return (
    <>
      <nav className="breadcrumbs" aria-label="Breadcrumb">
        <Link to="/">Trang chủ</Link>
        <span>/</span>
        <Link to="/dia-phuong">Địa phương</Link>
        <span>/</span>
        <span>{province.full_name}</span>
      </nav>

      <header className="area-hero">
        <div className="area-hero-copy">
          <span className="eyebrow">Hồ sơ địa phương</span>
          <h1>{province.full_name}</h1>
          <p>
            {provinceType} · {province.total_children} đơn vị hành chính cấp xã
          </p>
        </div>
        <div className="area-hero-meta">
          <span className="area-code-badge">Mã {province.code}</span>
          <span className="area-boundary-badge">Địa giới đang áp dụng</span>
        </div>
      </header>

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

      <section className="area-workspace">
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
              <MarketMap accessToken={accessToken} focusedArea={province} />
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
            Số liệu dân số và kinh tế sẽ xuất hiện sau khi được chuẩn hóa về
            đúng phiên bản địa giới.
          </p>
        </aside>
      </section>

      <WardList province={province} wards={wards} />
    </>
  )
}
