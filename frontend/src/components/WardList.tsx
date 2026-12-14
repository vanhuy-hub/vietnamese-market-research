/**
 * Danh sách xã/phường của một tỉnh có tìm kiếm client-side.
 *
 * Input: tỉnh cha và danh sách WardSummary nhẹ từ backend.
 * Output: các link canonical tới trang chi tiết xã/phường.
 * Logic lõi: normalize tiếng Việt trước khi lọc; không gọi lại API cho mỗi ký tự
 * vì toàn bộ danh sách cấp xã của tỉnh đã được tải một lần.
 * Thư viện: React state và Link của React Router.
 */
import { useMemo, useState } from 'react'
import { Link } from 'react-router'

import type { ProvinceDetail, WardSummary } from '../types/geography'
import { slugifyVietnamese, wardPath } from '../utils/geographyPath'
import { useTemporalLink } from '../utils/temporalSelection'

interface WardListProps {
  province: ProvinceDetail
  wards: WardSummary[]
}

function adminTypeLabel(adminType: string): string {
  switch (adminType) {
    case 'ward':
      return 'Phường'
    case 'commune':
      return 'Xã'
    case 'township':
      return 'Thị trấn'
    case 'special_zone':
      return 'Đặc khu'
    default:
      return adminType
  }
}

export function WardList({ province, wards }: WardListProps) {
  const [query, setQuery] = useState('')
  const temporalLink = useTemporalLink()
  const normalizedQuery = slugifyVietnamese(query)

  const filteredWards = useMemo(() => {
    if (!normalizedQuery) {
      return wards
    }

    return wards.filter((ward) =>
      slugifyVietnamese(`${ward.full_name} ${ward.code}`).includes(
        normalizedQuery,
      ),
    )
  }, [normalizedQuery, wards])

  return (
    <section className="ward-directory" aria-labelledby="ward-list-title">
      <div className="section-heading section-heading-row">
        <div>
          <span className="eyebrow">Đơn vị trực thuộc</span>
          <h2 id="ward-list-title">Danh sách đơn vị cấp xã</h2>
        </div>
        <span className="result-count">
          {filteredWards.length}/{wards.length} kết quả
        </span>
      </div>

      <label className="directory-filter">
        <span className="sr-only">Tìm đơn vị cấp xã trong tỉnh</span>
        <input
          type="search"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Tìm theo tên hoặc mã đơn vị"
        />
      </label>

      {filteredWards.length > 0 ? (
        <div className="ward-grid">
          {filteredWards.map((ward) => (
            <Link
              className="ward-card"
              key={ward.id}
              to={temporalLink(wardPath(
                province.code,
                province.name,
                ward.code,
                ward.name,
              ))}
            >
              <span>
                <strong>{ward.full_name}</strong>
                <small>Mã {ward.code}</small>
              </span>
              <span className="area-type-badge">
                {adminTypeLabel(ward.admin_type)}
              </span>
            </Link>
          ))}
        </div>
      ) : (
        <p className="empty-panel">
          {wards.length === 0
            ? 'Phiên bản địa giới này chưa có danh mục đơn vị cấp xã.'
            : 'Không tìm thấy đơn vị cấp xã phù hợp.'}
        </p>
      )}
    </section>
  )
}
