interface IndicatorIconProps {
  code: string
  domain: string
}

type IconKind =
  | 'area'
  | 'climate'
  | 'education'
  | 'enterprise'
  | 'industry'
  | 'investment'
  | 'logistics'
  | 'population'
  | 'soil'
  | 'tourism'
  | 'economy'
  | 'trend'

function iconKind(code: string, domain: string): IconKind {
  const value = `${code} ${domain}`.toLowerCase()
  if (/rain|precipitation|climate|weather/.test(value)) return 'climate'
  if (/tourism|travel/.test(value)) return 'tourism'
  if (/logistics|freight|transport/.test(value)) return 'logistics'
  if (/investment|fdi|construction|housing/.test(value)) return 'investment'
  if (/soil|natural|resource/.test(value)) return 'soil'
  if (/enterprise|business|company/.test(value)) return 'enterprise'
  if (/population|labor|employment|worker/.test(value)) return 'population'
  if (/area|density|land/.test(value)) return 'area'
  if (/industry|industrial|manufacturing/.test(value)) return 'industry'
  if (/education|school|student/.test(value)) return 'education'
  if (/economy|economic|grdp|trade|retail|revenue|market|income/.test(value)) {
    return 'economy'
  }
  return 'trend'
}

export function IndicatorIcon({ code, domain }: IndicatorIconProps) {
  const kind = iconKind(code, domain)

  return (
    <svg
      className="indicator-icon"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      {kind === 'climate' && (
        <>
          <path d="M7 15.5h9.5a4 4 0 0 0 .2-8A5.5 5.5 0 0 0 6.3 9.2 3.2 3.2 0 0 0 7 15.5Z" />
          <path d="m8 18-1 2M12 18l-1 2M16 18l-1 2" />
        </>
      )}
      {kind === 'enterprise' && (
        <>
          <path d="M4 21V6l8-3v18M12 9h8v12M7.5 8h1M7.5 12h1M7.5 16h1M15.5 13h1M15.5 17h1M2 21h20" />
        </>
      )}
      {kind === 'population' && (
        <>
          <circle cx="9" cy="8" r="3" />
          <circle cx="17" cy="9" r="2" />
          <path d="M3.5 20a5.5 5.5 0 0 1 11 0M14 15a4 4 0 0 1 6.5 3.1" />
        </>
      )}
      {kind === 'area' && (
        <>
          <path d="m3 6 5-3 8 3 5-3v15l-5 3-8-3-5 3V6Z" />
          <path d="M8 3v15M16 6v15" />
        </>
      )}
      {kind === 'industry' && (
        <>
          <path d="M3 21V10l6 3V9l6 4V7l6 3v11H3Z" />
          <path d="M7 17h1M12 17h1M17 17h1" />
        </>
      )}
      {kind === 'investment' && (
        <>
          <path d="M4 21V8l8-4 8 4v13M2 21h20" />
          <path d="M8 12h8M8 16h8M10 21v-3h4v3" />
          <path d="m17 4 2-2 2 2" />
        </>
      )}
      {kind === 'logistics' && (
        <>
          <path d="M3 6h11v11H3zM14 10h4l3 3v4h-7z" />
          <circle cx="7" cy="18" r="2" />
          <circle cx="17" cy="18" r="2" />
          <path d="M5 10h7" />
        </>
      )}
      {kind === 'tourism' && (
        <>
          <path d="M8 7V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" />
          <rect x="4" y="7" width="16" height="13" rx="2" />
          <path d="M4 12h16M9 10v4M15 10v4" />
        </>
      )}
      {kind === 'soil' && (
        <>
          <path d="M4 18h16M5 14h14M7 10h10" />
          <path d="M12 10V5" />
          <path d="M12 7c-3 0-5-2-5-4 3 0 5 1 5 4ZM12 6c3 0 5-2 5-4-3 0-5 1-5 4Z" />
        </>
      )}
      {kind === 'economy' && (
        <>
          <path d="M4 20V10M10 20V6M16 20V13M22 20H2" />
          <path d="m3 7 6-4 6 5 6-5" />
        </>
      )}
      {kind === 'education' && (
        <>
          <path d="M3 5.5A8 8 0 0 1 12 7v13a8 8 0 0 0-9-1.5v-13ZM21 5.5A8 8 0 0 0 12 7v13a8 8 0 0 1 9-1.5v-13Z" />
        </>
      )}
      {kind === 'trend' && (
        <>
          <path d="M4 19V5M4 19h16" />
          <path d="m7 15 4-4 3 2 5-6" />
        </>
      )}
    </svg>
  )
}
