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
  | 'population'
  | 'trend'

function iconKind(code: string, domain: string): IconKind {
  const value = `${code} ${domain}`.toLowerCase()
  if (/rain|precipitation|climate|weather/.test(value)) return 'climate'
  if (/enterprise|business|company/.test(value)) return 'enterprise'
  if (/population|labor|employment|worker/.test(value)) return 'population'
  if (/area|density|land/.test(value)) return 'area'
  if (/industry|industrial|manufacturing/.test(value)) return 'industry'
  if (/education|school|student/.test(value)) return 'education'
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
