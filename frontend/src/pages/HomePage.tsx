/**
 * Trang chủ giới thiệu hệ thống và cung cấp lối vào tra cứu địa phương.
 *
 * Input: summary và danh sách tỉnh từ route loader.
 * Output: hero search, thống kê hành chính và các tỉnh tiêu biểu.
 * Logic lõi: trang chỉ trình bày dữ liệu đã tính từ backend, không hard-code số
 * lượng tỉnh/xã để tránh sai khi boundary set thay đổi.
 * Thư viện: React Router để đọc loader data và tạo link.
 */
import { Link, useLoaderData } from 'react-router'

import { GeographyStats } from '../components/GeographyStats'
import { GlobalPlaceSearch } from '../components/GlobalPlaceSearch'
import { ProvinceCard } from '../components/ProvinceCard'
import type {
  GeographySummary,
  ProvinceSummary,
} from '../types/geography'

interface HomeLoaderData {
  summary: GeographySummary
  provinces: ProvinceSummary[]
}

export function HomePage() {
  const { summary, provinces } = useLoaderData() as HomeLoaderData
  const featuredProvinces = provinces.slice(0, 6)

  return (
    <>
      <section className="hero-section">
        <div className="hero-copy">
          <span className="eyebrow">Vietnam market intelligence</span>
          <h1>Hiểu thị trường Việt Nam từ từng địa phương</h1>
          <p>
            Tra cứu địa giới, bản đồ và hồ sơ tỉnh, xã/phường. Các lớp dân số,
            doanh nghiệp và công nghiệp sẽ được bổ sung theo năm và nguồn dữ
            liệu.
          </p>

          <div className="hero-actions">
            <Link className="primary-button" to="/dia-phuong">
              Khám phá {summary.province_count} tỉnh, thành phố
            </Link>
          </div>
        </div>

        <div className="hero-search-card">
          <span className="eyebrow">Tra cứu nhanh</span>
          <h2>Tìm tỉnh, xã hoặc phường</h2>
          <p>Nhập ít nhất hai ký tự rồi chọn đúng địa phương từ kết quả.</p>
          <GlobalPlaceSearch />
        </div>
      </section>

      <GeographyStats summary={summary} />

      <section className="content-section">
        <div className="section-heading section-heading-row">
          <div>
            <span className="eyebrow">Hồ sơ địa phương</span>
            <h2>Bắt đầu khám phá</h2>
          </div>
          <Link className="text-link" to="/dia-phuong">
            Xem tất cả tỉnh, thành phố →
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
    </>
  )
}
