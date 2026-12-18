# internal/autobrr (autobrr-equivalent)

Real-time release-announce automation: IRC/RSS announce monitoring, filter matching against
user-defined rules, and pushing a matched release straight to a download client or another
Castrarium domain (movies/series/music/requests) — materially faster than those domains' own
RSS-polling approach, since this reacts to an announce the instant it posts. See
`/THIRD_PARTY_LICENSES/autobrr/NOTICE.md` before porting any logic from autobrr here.

Scope reserved by #240; not yet implemented. Full milestone/issue breakdown (IRC client, filter
engine, UI, download-client/arr integration) is a later planning pass — see #240 for why it was
deliberately scoped out of that issue.
