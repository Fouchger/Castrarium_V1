/** Generic placeholder for every nav-section page that isn't built yet (#281's "coming soon"
 * half). Shows exactly what the real build task (/.test_castrarium reviewers and future
 * contributors alike) needs: which real app's screen to open and verify against before writing
 * any code here -- per AGENTS.md's "Reference fidelity verification" policy. */
export function ComingSoonPage({
  section,
  page,
  refNote,
  soonDomain,
}: {
  section: string
  page: string
  refNote: string
  soonDomain?: boolean
}) {
  return (
    <div className="coming-soon-page">
      <div className="crumb">
        Castrarium / {section}
        {page !== section ? ` / ${page}` : ''}
      </div>
      <h1>
        {page}
        {soonDomain && <span className="soon-tag">SOON</span>}
      </h1>
      <div className="ref-card">
        <span className="ref-label">Build this screen from</span>
        <span className="ref-text">{refNote}</span>
      </div>
      <div className="placeholder-box">Screen content goes here once the layout above is signed off.</div>
    </div>
  )
}
