/**
 * Thẻ tóm tắt một tỉnh/thành phố trong danh bạ quốc gia.
 *
 * Input: ProvinceSummary không chứa geometry.
 * Output: link tới route canonical của tỉnh.
 * Logic lõi: số liệu chỉ phản ánh dữ liệu backend; diện tích thiếu được hiển thị
 * rõ thay vì thay bằng 0.
 * Thư viện: Link của React Router.
 */
import { Link } from 'react-router'

import {
  fallbackProvinceVisual,
  provinceVisual,
} from '../data/provinceImages'
import type { ProvinceSummary } from '../types/geography'
import { provincePath } from '../utils/geographyPath'
import { useTemporalLink } from '../utils/temporalSelection'

interface ProvinceCardProps {
  province: ProvinceSummary
}

const numberFormatter = new Intl.NumberFormat('vi-VN', {
  maximumFractionDigits: 2,
})

export function ProvinceCard({ province }: ProvinceCardProps) {
  const visual = provinceVisual(province.name)
  const temporalLink = useTemporalLink()
  const townshipCount = province.township_count ?? 0

  return (
    <Link
      className="province-card"
      to={temporalLink(provincePath(province.code, province.name))}
    >
      <div className="province-card-image">
        <img
          src={visual.url}
          alt={`Hình ảnh ${province.full_name}`}
          loading="lazy"
          referrerPolicy="no-referrer"
          onError={(event) => {
            event.currentTarget.onerror = null
            event.currentTarget.src = fallbackProvinceVisual.url
          }}
        />
        <span>Nguồn ảnh: {visual.sourceLabel}</span>
      </div>

      <div className="province-card-body">
        <div className="province-card-heading">
          <span className="province-code">Mã {province.code}</span>
          <span className="province-card-action">Xem hồ sơ</span>
        </div>

        <h2>{province.full_name}</h2>

        <dl className="province-card-metrics">
          <div>
            <dt>Diện tích</dt>
            <dd>
              {province.area_km2 === null
                ? 'Chưa có dữ liệu'
                : `${numberFormatter.format(province.area_km2)} km²`}
            </dd>
          </div>
          <div>
            <dt>Đơn vị cấp xã</dt>
            <dd>{province.total_children > 0 ? numberFormatter.format(province.total_children) : 'Chưa có dữ liệu'}</dd>
          </div>
        </dl>

        {province.total_children > 0 && (
          <div className="province-card-breakdown">
            <span>{numberFormatter.format(province.commune_count)} xã</span>
            <span>{numberFormatter.format(province.ward_count)} phường</span>
            {townshipCount > 0 && <span>{numberFormatter.format(townshipCount)} thị trấn</span>}
            {province.special_zone_count > 0 && (
              <span>{numberFormatter.format(province.special_zone_count)} đặc khu</span>
            )}
          </div>
        )}
      </div>
    </Link>
  )
}
