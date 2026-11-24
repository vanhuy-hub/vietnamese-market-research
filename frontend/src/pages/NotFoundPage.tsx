/**
 * Trang 404 cho URL không khớp route nào.
 *
 * Input: không có.
 * Output: thông báo 404 và đường quay lại danh bạ.
 * Logic lõi: route wildcard luôn là nhánh cuối của router.
 * Thư viện: Link của React Router.
 */
import { Link } from 'react-router'

export function NotFoundPage() {
  return (
    <section className="standalone-error">
      <span className="eyebrow">404</span>
      <h1>Trang không tồn tại</h1>
      <p>Đường dẫn bạn truy cập không thuộc hệ thống tra cứu địa phương.</p>
      <Link className="primary-button" to="/dia-phuong">
        Xem danh sách địa phương
      </Link>
    </section>
  )
}
