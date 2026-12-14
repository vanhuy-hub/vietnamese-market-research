/**
 * Error boundary dùng chung cho lỗi loader và route không tồn tại.
 *
 * Input: lỗi được React Router bắt trong quá trình match/load route.
 * Output: thông báo an toàn và link quay lại danh bạ.
 * Logic lõi: chỉ hiển thị status/message cần thiết, không lộ stack trace.
 * Thư viện: error utilities của React Router.
 */
import {
  isRouteErrorResponse,
  Link,
  useRouteError,
} from 'react-router'
import { useTemporalLink } from '../utils/temporalSelection'

export function RouteErrorPage() {
  const error = useRouteError()
  const temporalLink = useTemporalLink()
  let title = 'Không tải được trang'
  let message = 'Đã xảy ra lỗi khi tải dữ liệu địa phương.'

  if (isRouteErrorResponse(error)) {
    title = error.status === 404 ? 'Không tìm thấy địa phương' : title
    message =
      typeof error.data === 'string'
        ? error.data
        : `API trả về HTTP ${error.status}.`
  } else if (error instanceof Error) {
    message = error.message
  }

  return (
    <main className="standalone-error">
      <span className="eyebrow">Có lỗi xảy ra</span>
      <h1>{title}</h1>
      <p>{message}</p>
      <Link className="primary-button" to={temporalLink('/dia-phuong')}>
        Quay lại danh sách địa phương
      </Link>
    </main>
  )
}
