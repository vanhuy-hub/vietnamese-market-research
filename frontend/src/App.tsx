/**
 * Layout gốc của website nghiên cứu thị trường.
 *
 * Input: route con do React Router cung cấp qua Outlet.
 * Output: header điều hướng, vùng nội dung và footer dùng chung.
 * Logic lõi: NavLink phản ánh route đang active; layout không tải dữ liệu để
 * mỗi page tự sở hữu request của mình.
 * Thư viện: React Router (NavLink, Link, Outlet).
 */
import { Link, NavLink, Outlet } from 'react-router'

import { BoundarySetSelector } from './components/BoundarySetSelector'
import { SignedChatEntry } from './features/signed-chat/SignedChatEntry'
import { useTemporalLink } from './utils/temporalSelection'
import './App.css'

function App() {
  const temporalLink = useTemporalLink()
  return (
    <div className="site-shell">
      <header className="site-header">
        <Link className="brand" to={temporalLink('/')}>
          <span className="brand-mark">VN</span>
          <span>
            <strong>Market Atlas</strong>
            <small>Nghiên cứu thị trường Việt Nam</small>
          </span>
        </Link>

        <nav className="site-nav" aria-label="Điều hướng chính">
          <NavLink to={temporalLink('/')} end>
            Trang chủ
          </NavLink>
          <NavLink to={temporalLink('/dia-phuong')}>Địa phương</NavLink>
        </nav>

        <BoundarySetSelector />
      </header>

      <main className="site-main">
        <Outlet />
      </main>

      <footer className="site-footer">
        <span>Market Atlas Việt Nam</span>
        <span>Dữ liệu địa giới từ PostGIS · Số liệu có ghi nguồn và năm</span>
      </footer>

      <SignedChatEntry />
    </div>
  )
}

export default App
