/** Điều hướng hồ sơ bằng URL; giữ bộ địa giới, năm và snapshot đang chọn. */
import { Link, useSearchParams } from 'react-router'

const tabs = [
  { key: 'hanh-chinh', label: 'Hành chính', icon: '⌂' },
  { key: 'ha-tang', label: 'Cơ sở hạ tầng', icon: '↗' },
  { key: 'tai-nguyen', label: 'Tài nguyên thiên nhiên', icon: '♧' },
  { key: 'quy-hoach', label: 'Quy hoạch', icon: '▧' },
  { key: 'doanh-nghiep', label: 'Doanh nghiệp', icon: '▦' },
  { key: 'kinh-te', label: 'Chỉ số kinh tế', icon: '▤' },
  { key: 'so-sanh', label: 'So sánh địa phương', icon: '⇄' },
  { key: 'phap-ly', label: 'Pháp lý', icon: '§' },
  { key: 'tin-tuc', label: 'Tin tức', icon: '▧' },
] as const
export type LocalProfileTab = (typeof tabs)[number]['key']

export function useLocalProfileTab(): LocalProfileTab {
  const [search] = useSearchParams()
  return tabs.find(tab => tab.key === search.get('tab'))?.key ?? 'hanh-chinh'
}

export function LocalProfileTabs({ active }: { active: LocalProfileTab }) {
  const [search] = useSearchParams()
  return (
    <nav className="province-profile-tabs" aria-label="Các mục trong hồ sơ địa phương">
      {tabs.map(tab => {
        const target = new URLSearchParams(search)
        target.set('tab', tab.key)
        return <Link key={tab.key} to={{ search: target.toString() }}
          aria-current={active === tab.key ? 'page' : undefined} preventScrollReset>
          <span aria-hidden="true" className="profile-tab-icon">{tab.icon}</span>{tab.label}
        </Link>
      })}
    </nav>
  )
}

export function ProfileEmptySection({ title, description }: { title: string; description: string }) {
  return <section className="profile-empty-section">
    <span className="eyebrow">Hồ sơ địa phương</span>
    <h2>{title}</h2>
    <p>{description}</p>
  </section>
}
