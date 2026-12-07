/**
 * Trang chủ giới thiệu hệ thống và cung cấp lối vào tra cứu địa phương.
 *
 * Input: summary và danh sách tỉnh từ route loader.
 * Output: hero search, thống kê hành chính và các tỉnh tiêu biểu.
 * Logic lõi: trang chỉ trình bày dữ liệu đã tính từ backend, không hard-code số
 * lượng tỉnh/xã để tránh sai khi boundary set thay đổi.
 * Thư viện: React Router để đọc loader data và tạo link.
 */
import { useCallback, useState } from 'react'
import { Link, useLoaderData } from 'react-router'

import { GeographyStats } from '../components/GeographyStats'
import { GlobalPlaceSearch } from '../components/GlobalPlaceSearch'
import { MarketHighlightsSection } from '../components/MarketHighlightsSection'
import { MarketScreeningSection } from '../components/MarketScreeningSection'
import { NationalMarketMapSection } from '../components/NationalMarketMapSection'
import { ProvinceCard } from '../components/ProvinceCard'
import { VIETNAM_HERO_IMAGE } from '../data/provinceImages'
import type {
  GeographySummary,
  ProvinceSummary,
} from '../types/geography'
import type { MarketIndicatorSummary } from '../types/market'

interface HomeLoaderData {
  summary: GeographySummary
  provinces: ProvinceSummary[]
  marketYears: number[]
  availableIndicators: MarketIndicatorSummary[]
  boundaryCode: string
}

export function HomePage() {
  const {
    summary,
    provinces,
    marketYears,
    availableIndicators,
    boundaryCode,
  } = useLoaderData() as HomeLoaderData
  const [selectedAreaID, setSelectedAreaID] = useState<number | null>(
    provinces[0]?.id ?? null,
  )
  const effectiveSelectedAreaID = provinces.some(
    (province) => province.id === selectedAreaID,
  )
    ? selectedAreaID
    : provinces[0]?.id ?? null
  const selectedProvince = provinces.find(
    (province) => province.id === effectiveSelectedAreaID,
  )
  const featuredProvinces = provinces.slice(0, 6)
  const accessToken = import.meta.env.WEMAP_ACCESS_TOKEN ?? ''
  const latestMarketYear = marketYears.at(-1) ?? null
  const totalChildAreas =
    summary.commune_count + summary.ward_count + summary.special_zone_count
  const handleMapSelection = useCallback((areaID: number) => {
    setSelectedAreaID(areaID)
  }, [])

  return (
    <div className="home-page">
      <section className="hero-section home-hero-banner">
        <img
          className="home-hero-background"
          src={VIETNAM_HERO_IMAGE}
          alt="Việt Nam của tôi"
          referrerPolicy="no-referrer"
        />
        <div className="home-hero-content">
          <span className="home-hero-kicker">VN · Tra cứu toàn quốc</span>
          <h1>
            Tra cứu {summary.province_count} tỉnh, thành phố Việt Nam
          </h1>
          <p>
            Bản đồ, hồ sơ kinh tế và dữ liệu hành chính trên cùng một nền tảng
            có nguồn gốc rõ ràng.
          </p>
          <div className="home-hero-summary" aria-label="Thống kê địa giới">
            <span>
              <strong>{summary.province_count}</strong> Tỉnh/TP
            </span>
            <i aria-hidden="true">•</i>
            <span>
              <strong>{totalChildAreas.toLocaleString('vi-VN')}</strong>{' '}
              Đơn vị cấp xã
            </span>
          </div>
        </div>
      </section>

      <section className="home-search-strip" aria-label="Tra cứu nhanh">
        <div>
          <span className="eyebrow">Tìm kiếm địa phương</span>
          <strong>Tìm tỉnh, xã hoặc phường</strong>
        </div>
        <GlobalPlaceSearch />
        <Link className="primary-button" to="/dia-phuong">
          Xem danh bạ địa phương
        </Link>
      </section>

      <GeographyStats summary={summary} />

      <NationalMarketMapSection
        accessToken={accessToken}
        boundaryCode={boundaryCode}
        indicators={availableIndicators}
        years={marketYears}
        selectedAreaID={effectiveSelectedAreaID}
        onSelectArea={handleMapSelection}
      />

      {selectedProvince && (
        <MarketHighlightsSection
          key={`home-highlights-${selectedProvince.id}-${latestMarketYear ?? 'empty'}`}
          areaID={selectedProvince.id}
          areaName={selectedProvince.full_name}
          year={latestMarketYear}
        />
      )}

      <MarketScreeningSection
        key={`home-screening-${boundaryCode}`}
        boundaryCode={boundaryCode}
        indicators={availableIndicators}
        years={marketYears}
      />

      <section className="content-section">
        <div className="section-heading section-heading-row">
          <div>
            <span className="eyebrow">Hồ sơ địa phương</span>
            <h2>Bắt đầu khám phá</h2>
          </div>
          <Link className="text-link" to="/dia-phuong">
            Xem tất cả tỉnh, thành phố
          </Link>
        </div>

        <div className="province-grid">
          {featuredProvinces.map((province) => (
            <ProvinceCard key={province.id} province={province} />
          ))}
        </div>
      </section>

      <section className="feature-grid" aria-label="Chức năng hệ thống">
        <article>
          <span className="feature-number">01</span>
          <h2>Bản đồ số</h2>
          <p>Quan sát ranh giới tỉnh và xã/phường lấy trực tiếp từ PostGIS.</p>
        </article>
        <article>
          <span className="feature-number">02</span>
          <h2>Hồ sơ thị trường</h2>
          <p>Tập hợp chỉ tiêu có năm, đơn vị tính và nguồn dữ liệu rõ ràng.</p>
        </article>
        <article>
          <span className="feature-number">03</span>
          <h2>Hỗ trợ quyết định</h2>
          <p>So sánh và sàng lọc địa bàn theo nhu cầu nghiên cứu đầu tư.</p>
        </article>
      </section>
    </div>
  )
}
