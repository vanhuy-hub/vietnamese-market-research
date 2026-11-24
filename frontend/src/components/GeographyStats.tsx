/**
 * Hiển thị các thống kê tổng quan lấy từ gis.admin_areas.
 *
 * Input: GeographySummary do route loader tải từ backend.
 * Output: nhóm thẻ số lượng tỉnh, xã, phường và đặc khu.
 * Logic lõi: chỉ định dạng số ở UI; không tính lại dữ liệu nghiệp vụ phía client.
 * Thư viện: React JSX, không có dependency ngoài.
 */
import type { GeographySummary } from '../types/geography'

interface GeographyStatsProps {
  summary: GeographySummary
}

const numberFormatter = new Intl.NumberFormat('vi-VN')

export function GeographyStats({ summary }: GeographyStatsProps) {
  const items = [
    ['Tỉnh, thành phố', summary.province_count],
    ['Xã', summary.commune_count],
    ['Phường', summary.ward_count],
    ['Đặc khu', summary.special_zone_count],
  ] as const

  return (
    <section className="stat-grid" aria-label="Thống kê đơn vị hành chính">
      {items.map(([label, value]) => (
        <article className="stat-card" key={label}>
          <strong>{numberFormatter.format(value)}</strong>
          <span>{label}</span>
        </article>
      ))}
    </section>
  )
}
