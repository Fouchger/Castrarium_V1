import { Link } from 'react-router-dom'
import { TMDB_POSTER_BASE } from '../api/tmdb'
import { IssueStatus, IssueType, type IssueView } from '../api/types'
import { useApiGet } from '../hooks/useApiGet'

function issueTitle(issue: IssueView): string {
  return issue.media.title || issue.media.name || 'Untitled'
}

function issueTypeLabel(t: IssueType): string {
  switch (t) {
    case IssueType.Video:
      return 'Video'
    case IssueType.Audio:
      return 'Audio'
    case IssueType.Subtitles:
      return 'Subtitles'
    default:
      return 'Other'
  }
}

function statusPill(status: IssueStatus): { label: string; className: string } {
  return status === IssueStatus.Resolved
    ? { label: 'Resolved', className: 'status-pill status-pill-available' }
    : { label: 'Open', className: 'status-pill status-pill-requested' }
}

/** Issues (#93): every issue the signed-in user may see -- their own reports, or (with
 * ManageIssues/ViewIssues) every report in the system, same server-side scoping posture as #91's
 * Requests page. Each row links to the issue's own detail/comment thread page. Deliberately
 * no status/sort filter or pagination footer here, matching #91's own disclosed scope decision:
 * GET /issue has no server-side filtering/pagination to drive them yet. */
export function IssuesPage() {
  const { loading, error, data } = useApiGet<IssueView[]>('/issue')

  return (
    <div>
      <h1>Issues</h1>
      {loading && <p className="empty-state">Loading…</p>}
      {error && <p className="error-text">{error}</p>}
      {!loading && !error && (data?.length ?? 0) === 0 && <p className="empty-state">No issues reported.</p>}

      {!loading && !error && data && data.length > 0 && (
        <div className="request-list">
          {data.map((issue) => {
            const pill = statusPill(issue.status)
            return (
              <Link className="issue-row" to={`/issues/${issue.id}`} key={issue.id}>
                {issue.media.posterPath ? (
                  <img className="request-poster" src={`${TMDB_POSTER_BASE}${issue.media.posterPath}`} alt={issueTitle(issue)} />
                ) : (
                  <div className="request-poster request-poster-placeholder">No poster</div>
                )}
                <div className="request-info">
                  <p className="request-title">{issueTitle(issue)}</p>
                  <p className="meta-text">{issueTypeLabel(issue.issueType)} issue</p>
                  <p className="meta-text">Reported by {issue.reportedBy.displayName}</p>
                </div>
                <span className={pill.className}>{pill.label}</span>
              </Link>
            )
          })}
        </div>
      )}
    </div>
  )
}
