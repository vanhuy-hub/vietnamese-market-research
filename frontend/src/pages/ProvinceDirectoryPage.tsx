/**
 * Danh bạ 34 tỉnh/thành phố của boundary set đang active.
 *
 * Input: summary và ProvinceSummary[] từ route loader.
 * Output: thống kê, tìm kiếm client-side và lưới link tới trang tỉnh.
 * Logic lõi: chỉ lọc 34 phần tử đã tải; không phát sinh request theo từng phím.
 * Thư viện: React state, React Router loader data.
 */
import { useMemo, useState } from 'react'
import { useLoaderData } from 'react-router'

import { GeographyStats } from '../components/GeographyStats'
import { GlobalPlaceSearch } from '../components/GlobalPlaceSearch'
import { ProvinceCard } from '../components/ProvinceCard'
import type {
  GeographySummary,
  ProvinceSummary,
} from '../types/geography'
import { slugifyVietnamese } from '../utils/geographyPath'
import { pinDaNangFirst } from '../utils/provinceDisplayOrder'

interface DirectoryLoaderData {
  summary: GeographySummary
  provinces: ProvinceSummary[]
}

export function ProvinceDirectoryPage() {
  const { summary, provinces } = useLoaderData() as DirectoryLoaderData
  const [query, setQuery] = useState('')
  const normalizedQuery = slugifyVietnamese(query)

  const filteredProvinces = useMemo(() => {
    const matches = normalizedQuery
      ? provinces.filter((province) =>
          slugifyVietnamese(
            `${province.full_name} ${province.name} ${province.code}`,
          ).includes(normalizedQuery),
        )
      : provinces

    return pinDaNangFirst(matches)
  }, [normalizedQuery, provinces])

  return (
    <>
      <header className="page-hero">
        <span className="eyebrow">Danh bạ địa phương</span>
        <h1>
          Tra cứu {summary.province_count} tỉnh, thành phố Việt Nam
        </h1>
        <p>
          Chọn một địa phương để xem bản đồ, thông tin hành chính và danh sách
          xã/phường trực thuộc.
        </p>
      </header>

      <GeographyStats summary={summary} />

      <section className="directory-toolbar">
        <label>
          <span>Tìm trong danh sách tỉnh, thành phố</span>
          <input
            type="search"
            value={query}
            onChange={(event) => setQuery(event.target.value)}
            placeholder="Ví dụ: Bắc Ninh, Hà Nội hoặc mã 24"
          />
        </label>

        <div className="directory-global-search">
          <GlobalPlaceSearch />
        </div>
      </section>

      <div className="directory-result-heading">
        <strong>{filteredProvinces.length} địa phương</strong>
        <span>Dữ liệu theo phiên bản địa giới bạn đã chọn</span>
      </div>

      {filteredProvinces.length > 0 ? (
        <div className="province-grid">
          {filteredProvinces.map((province) => (
            <ProvinceCard key={province.id} province={province} />
          ))}
        </div>
      ) : (
        <p className="empty-panel">Không tìm thấy tỉnh/thành phố phù hợp.</p>
      )}
    </>
  )
}
