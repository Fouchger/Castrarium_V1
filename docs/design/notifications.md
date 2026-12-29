# Design: notifications and Connect

Status: **proposed** · Issue: [#777](https://github.com/Fouchger/Castrarium/issues/777) · Review: [#682](https://github.com/Fouchger/Castrarium/issues/682)

## 1. Purpose and sources

Every message Castrarium sends out. There are two main systems and one delivery queue.

| System | For | Configured at | Behaviour from |
|---|---|---|---|
| Request notifications | People: requests and issues | Settings > Notifications, and each user's profile | Seerr `262787e421`: `server/lib/notifications`, `server/subscriber` |
| Connect | Other services: library, indexer and system events | Settings > Connect | Sonarr `f8e9c8e6c3`, Radarr `1652275184`, Lidarr, Readarr and Prowlarr: `src/NzbDrone.Core/Notifications` |

Grabber (autobrr), cross-seed, clean-up (qbit_manage) and subtitle (Bazarr) notifications keep their own settings and
payloads (section 3.6) and use the same queue.

`Have` = works today. `Partial` = differs from upstream. `Build` = not there. Nothing upstream is left out.

## 2. Features

### 2.1 Request notification agents

| Agent | State | Work |
|---|---|---|
| Discord | Partial | Embed with link, fields and footer; translated; per-user locale; admin mentions (#688) |
| Email (SMTP) | Partial | HTML templates for request, issue, reset password, generated password and test, in our colours (#742); PGP; public logo; admin recipients (#688) |
| Gotify | Partial | Click-through extras, locale |
| ntfy | Partial | Poster attachment, click link, locale |
| Pushbullet | Partial | Admins' own devices (#688) |
| Pushover | Partial | Poster, HTML, priority, link, sound list, admins (#688) |
| Slack | Partial | Blocks with fields, poster and button |
| Telegram | Partial | Poster, link, admins' own chats (#688) |
| Web Push | Build | VAPID keys, service worker, subscriptions (#697, #712) |
| Webhook | Partial | All template variables (3.5) |
| Test button per agent, system and per user | Partial | |

### 2.2 Request and issue events

| Event | Bit | State |
|---|---|---|
| Request pending approval | 2 | Have (admins not alerted: #688) |
| Request approved | 4 | Have |
| Available | 8 | Have |
| Request failed | 16 | Build (#742) |
| Test | 32 | Have |
| Declined | 64 | Have |
| Automatically approved | 128 | Have |
| Issue reported / comment / resolved / reopened | 256 / 512 / 1024 / 2048 | Build (#689) |
| Automatically requested from watchlist | 4096 | Build (#696) |
| Choosing no types sends nothing | | Build: today it sends everything (#692) |

Music and book requests ([requests-and-users.md](requests-and-users.md)) use the same events and bits.

### 2.3 Connect triggers

S = Sonarr (series), R = Radarr (movies), L = Lidarr (music), B = Readarr (books), P = Prowlarr (indexer grabs).

| Trigger | Apps | State |
|---|---|---|
| `onGrab` | S R L B P | Have for S R; Build for L B P |
| `onDownload` / `onReleaseImport`, `onUpgrade` | S R L B | Have for S R; Build for L B |
| `onImportComplete` | S | Partial: a season pack fires it once; movies never |
| `onRename` | S R L B | Have for S R; Build for L B |
| `onSeriesAdd`, `onSeriesDelete`, `onEpisodeFileDelete`, `…ForUpgrade` | S | Have |
| `onMovieAdded`, `onMovieDelete`, `onMovieFileDelete`, `…ForUpgrade` | R | Have |
| `onArtistAdd`, `onArtistDelete`, `onAlbumDelete`, `onTrackRetag` | L | Build |
| `onAuthorAdded`, `onAuthorDelete`, `onBookDelete`, `onBookFileDelete`, `…ForUpgrade`, `onBookRetag` | B | Build |
| `onDownloadFailure`, `onImportFailure` | L B | Build |
| `onSubtitleDownloaded` ("On Subtitle Downloaded"; new, from [subtitles.md](subtitles.md)) | S R | Build |
| `onHealthIssue`, `includeHealthWarnings` | S R L B P | Partial: full health check list is in [platform.md](platform.md) (#740) |
| `onHealthRestored` | S R L P | Partial |
| `onApplicationUpdate` | S R L B P | Have |
| `onManualInteractionRequired` | S R | Partial: must be stored, once per download |

### 2.4 Connect providers

Fields are the union of the source applications'; a field only one application has shows for that kind only.
`Have` = registered today (`internal/connect`); each still needs a golden-file send test.

| Provider (`implementation`) | Fields | State |
|---|---|---|
| Apprise | serverUrl, configurationKey, statelessUrls, notificationType, tags, includePoster, authUsername, authPassword | Have |
| CustomScript | path, arguments (hidden field, kept for imported settings) | Partial: `arguments`, variables (3.5) |
| Discord | webHookUrl, username, avatar, author, onGrabFields, onImportFields, onManualInteractionFields | Have |
| Email | server, port, useEncryption, username, password, from, to, cc, bcc | Have |
| Goodreads bookshelves (books) | signIn, accessToken, accessTokenSecret, userName, addIds, removeIds; the user's own API key and secret ([books.md](books.md)) | Build |
| Goodreads owned books (books) | sign-in fields as above, condition, description, location | Build |
| Hardcover owned books (books) | condition; uses the owner's Hardcover token. Marks imported books owned | Build |
| Gotify | server, appToken, priority, includePoster, metadataLinks, preferredMetadataLink | Have |
| Join | apiKey, deviceNames, deviceIds, priority | Have |
| Kavita (books) | host, port, useSsl, apiKey, notify | Build |
| Mailgun | apiKey, useEuEndpoint, from, senderDomain, recipients | Have |
| MediaBrowser (Emby / Jellyfin) | host, port, useSsl, urlBase, apiKey, notify, updateLibrary, mapFrom, mapTo | Have |
| Notifiarr | apiKey | Partial: payload and per-kind path (3.5) |
| Ntfy | serverUrl, accessToken, username, password, priority, topics, tags, clickUrl, headers | Have |
| PlexServer | server (plex.tv), host, port, useSsl, urlBase, authToken, updateLibrary, mapFrom, mapTo | Have |
| Plugin | The fields in the plugin's manifest; calls `POST /notification/send` ([music.md](music.md) section 3.7) | Build |
| Prowl | apiKey, priority | Have |
| PushBullet | apiKey, deviceIds, channelTags, senderId | Have |
| Pushcut | notificationName, apiKey, timeSensitive, includePoster, metadataLinks | Have |
| Pushover | apiKey, userKey, devices, priority, retry, expire, ttl, sound, encryptionKey | Have |
| Pushsafer | apiKey, deviceIds, priority, retry, expire, sound, vibration, icon, iconColor | Have |
| SendGrid | apiKey, from, recipients | Have |
| Signal | host, port, useSsl, senderNumber, receiverId, authUsername, authPassword | Have |
| Simplepush | key, event | Have |
| Slack | webHookUrl, username, icon, channel | Have |
| Subsonic (music, books) | host, port, urlBase, useSsl, username, password, notify, updateLibrary | Build |
| SynologyIndexer | updateLibrary | Partial: runs `/usr/syno/bin/synoindex`, which the user mounts into the worker; Test fails with "synoindex not available" otherwise, as Sonarr |
| Telegram | botToken, chatId, topicId, sendSilently, includeAppNameInTitle, includeInstanceNameInTitle, metadataLinks, linkPreview | Have |
| Trakt | the user's own Trakt app `clientId`, `clientSecret`; device-code sign-in; tokens refreshed | Partial: device-code sign-in |
| Twitter | consumerKey, consumerSecret, access tokens, mention, directMessage, sign-in | Have |
| Webhook | url, method, username, password, headers | Partial: payload (3.5) |
| Xbmc (Kodi) | host, port, useSsl, urlBase, username, password, displayTime, notify, updateLibrary, cleanLibrary, alwaysUpdate | Have |

Sign-in for Plex, Trakt, Twitter and Goodreads goes straight to that service with the user's own app keys. Upstream
uses another project's sign-in proxy for some of them; we do not call it.

### 2.5 Connect behaviour

| Feature | State |
|---|---|
| Add, edit, delete, test; secrets masked | Have |
| Sign in with Plex, Trakt, Twitter, Goodreads | Partial |
| Tag filter | Have |
| Kind switches per connection: movies, series, music, books, indexer | Partial: movies and series today |
| Each provider offers only the events upstream says it supports | Partial: providers without a list offer all |
| Test all | Build |
| Failure back-off, status, health warning | Build |
| Deliveries survive a restart and are retried | Build (#761) |
| Media server updates batched until the import finishes | Build |

As Sonarr, there is no bulk edit of connections.

## 3. Behaviour

### 3.1 Who receives a request notification

"System" is the agent configured by the admin. "Admins" are users with the permission, never the person who did the
thing. "User" is a person's own address or device.

| Event | System | Admins | User | Title text |
|---|---|---|---|---|
| Pending | yes | Manage Requests | | New {Movie/Series/Music/Book} Request |
| Auto-approved | yes | Manage Requests | | … Request Automatically Approved |
| Approved | yes | | requester | … Request Approved |
| Declined | yes | | requester | … Request Declined |
| Available | yes | | requester | … Now Available |
| Failed | yes | Manage Requests | | … Request Failed |
| Auto-requested | | | requester | … Request Automatically Submitted |
| Issue reported | yes | Manage Issues | | New {Video/Audio/Subtitle} Issue Reported |
| Issue comment | yes | Manage Issues | creator, if not a manager and not the author | New Comment on … Issue |
| Issue resolved / reopened | yes | Manage Issues | creator, if not a manager and not the actor | … Issue Resolved / Reopened |

- An approval of something already available sends **Available** instead.
- Available is sent once, when the movie, every requested season, every requested album or every requested book format
  is available.
- Email, Web Push, and per-user Discord, Telegram, Pushbullet and Pushover are personal; Gotify, ntfy, Slack and
  Webhook are system only. Email has no system send.
- A user with no saved choice gets every type by email and Web Push and nothing elsewhere.
- Discord mentions also need `enableMentions`; a role id is added when set.
- Web Push carries the count of pending requests for the app badge.

### 3.2 Content

| Field | Value |
|---|---|
| subject | `Title (Year)`; music `Artist - Album`, books `Author - Title` |
| message | Overview, cut at about 500 characters on a word; issues use the first comment |
| image | TMDB poster `w600_and_h900_bestv2` (music and books: cover), when `embedPoster` |
| extra | Requested Seasons (or Albums, Formats); Affected Season, Affected Episode |
| link | The title page or `/issues/{id}` under `applicationUrl`, including the URL base; only when an application URL is set |
| language | The recipient's locale; system agents use the agent's `locale`. Text comes from the web app's message files (#707) |

### 3.3 Agent settings

All agents: `enabled`, `types` (bit mask; not email), `embedPoster`. A new agent has `types` 0, which means none. The
upgrade turns a stored 0 on an already enabled agent into "all", so nobody goes quiet.

| Agent | Options | Work |
|---|---|---|
| discord | `webhookUrl`, `webhookRoleId`, `webhookThreadId`, `botUsername`, `botAvatarUrl`, `enableMentions`, `locale`, `useUserLocale` | locale, useUserLocale |
| slack | `webhookUrl`, `locale` | locale |
| email | `emailFrom`, `senderName`, `smtpHost`, `smtpPort`, `secure`, `requireTls`, `ignoreTls`, `allowSelfSigned`, `authUser`, `authPass`, `userEmailRequired`, `usePublicLogo`, `pgpPrivateKey`, `pgpPassword` | logo, PGP |
| telegram | `botAPI`, `botUsername`, `chatId`, `messageThreadId`, `sendSilently` | |
| pushbullet | `accessToken`, `channelTag` | |
| pushover | `accessToken`, `userToken`, `sound` | |
| webhook | `webhookUrl`, `jsonPayload`, `authHeader`, `customHeaders`, `supportVariables` | |
| gotify | `url`, `token`, `priority`, `locale` | locale |
| ntfy | `url`, `topic`, `tags`, `priority`, username/password or token, `locale` | locale |
| webpush | VAPID key pair generated on first start | keys |

Per user: `pgpKey`, `discordIds`, `pushbulletAccessToken`, `pushoverApplicationToken`, `pushoverUserKey`,
`pushoverSound`, `telegramChatId`, `telegramMessageThreadId`, `telegramSendSilently`, and `notificationTypes` per
agent. A per-user tab is shown only when the system agent is enabled. Account emails (password reset, generated
password) use the email agent's SMTP settings.

### 3.4 Connect rules

| Rule | Detail |
|---|---|
| Kind | Sent only when the connection's switch for that kind is on |
| Tags | No tags: everything. With tags: only titles (or indexers, for `onGrab` from an indexer) sharing one. Health and update events ignore tags |
| Upgrade | `onDownload` with old files also needs `onUpgrade`; a delete for upgrade also needs `…ForUpgrade` |
| Health | Warnings only with "Include Health Warnings"; nothing during the start-up grace period |
| Back-off | A failing connection is skipped for 1, 5, 15, 30, then 60 minutes; a success steps down one level. No escalation in the first 5 minutes after the first failure or 15 minutes after start. Waiting deliveries stay queued and do not use up attempts. Test and Test all always send |
| Test all | Tests every enabled connection; answers `[{id, isValid, validationFailures}]`, 400 if any failed |
| Media servers | Updates collect per title and are sent when that download's import, a rename, a delete or a subtitle download finishes. Music libraries: Plex, Jellyfin, Emby, Subsonic; books: Plex, Jellyfin, Kavita, Subsonic |
| Messages | Titles as upstream ("Episode Grabbed", "Movie Downloaded", and so on); the app name is Castrarium |

Plex, Jellyfin and Emby are refreshed only through a Connect connection, with path mapping. The built-in refresh that
sends container paths is removed (#608); the upgrade creates a connection from the saved media server settings.

### 3.5 Webhooks, scripts and variables

Upstream names exactly, so existing receivers and scripts work unchanged. `instanceName` is `Castrarium`, editable in
Settings > General. The acceptance test is a golden file per application, trigger and channel, made from the
upstream classes named here; those classes win over this summary.

**Connect webhook.** Every payload has `eventType`, `instanceName`, `applicationUrl`.

| `eventType` | Body (series; movies) |
|---|---|
| `Grab` | `series, episodes, release` ; `movie, remoteMovie, release`; plus `downloadClient, downloadClientType, downloadId, customFormatInfo` |
| `Download` | `series, episodes, episodeFile, release` ; `movie, remoteMovie, movieFile, release`; plus `isUpgrade, downloadClient, downloadClientType, downloadId, deletedFiles, customFormatInfo` |
| `Download` (import complete) | `series, episodes, episodeFiles, downloadClient, downloadClientType, downloadId, release, sourcePath, destinationPath` |
| `Rename` | `series, renamedEpisodeFiles` ; `movie, renamedMovieFiles` (file plus `previousRelativePath, previousPath`) |
| `SeriesAdd` ; `MovieAdded` | `series` ; `movie, addMethod` |
| `SeriesDelete` ; `MovieDelete` | `series, deletedFiles` ; `movie, deletedFiles, movieFolderSize` |
| `EpisodeFileDelete` ; `MovieFileDelete` | `series, episodes, episodeFile, deleteReason` ; `movie, movieFile, deleteReason` |
| `Health`, `HealthRestored` | `level, message, type, wikiUrl` |
| `ApplicationUpdate` | `message, previousVersion, newVersion` |
| `ManualInteractionRequired` | title, `episodes`, `downloadInfo, downloadClient, downloadClientType, downloadId, downloadStatus, downloadStatusMessages, customFormatInfo, release` |
| `SubtitleDownloaded` (ours) | `series, episodes` or `movie`, `subtitle {language, forced, hi, provider, score, path}` |
| `Test` | The sample series or movie |

| Object | Fields |
|---|---|
| `series` | `id, title, titleSlug, path, tvdbId, tvMazeId, tmdbId, imdbId, malIds, aniListIds, type, year, genres, images, tags, originalLanguage, originalCountry` |
| `movie` | `id, title, year, filePath, releaseDate, folderPath, tmdbId, imdbId, overview, genres, images, tags, originalLanguage` |
| `remoteMovie` | `tmdbId, imdbId, title, year` |
| `images[]` | `coverType, url, remoteUrl` |
| `episodes[]` | `id, episodeNumber, seasonNumber, title, overview, airDate, airDateUtc, seriesId, tvdbId, finaleType` |
| `episodeFile`, `movieFile` | `id, relativePath, path, quality, qualityVersion, releaseGroup, sceneName, size, dateAdded, languages, mediaInfo, sourcePath, recycleBinPath`; movies also `indexerFlags` |
| `mediaInfo` | `audioChannels, audioCodec, audioLanguages, height, width, subtitles, videoCodec, videoDynamicRange, videoDynamicRangeType` |
| `release` (grab) | `releaseTitle, indexer, size, indexerFlags`; series also `releaseType`; `quality, qualityVersion, releaseGroup, customFormatScore, customFormats, languages` |
| `downloadInfo` | `quality, qualityVersion, title, indexer, size` |
| `customFormatInfo` | `customFormats[] {id, name}, customFormatScore` |
| `downloadStatusMessages[]` | `title, messages` |

Music, book and indexer webhooks follow Lidarr's, Readarr's and Prowlarr's `Webhook*Payload.cs` in the same way.
Their `eventType`s add `DownloadFailure, ImportFailure, Retag, ArtistAdd, ArtistDelete, AlbumDelete, AuthorAdded,
AuthorDelete, BookDelete, BookFileDelete`.

**Notifiarr** receives the webhook payload of the matching application with `X-API-Key`, at
`/api/v1/notification/{sonarr|radarr|lidarr|readarr|prowlarr}`. A 400 is logged and does not back off, as upstream.

**Custom scripts.** Prefix `sonarr_`, `radarr_`, `lidarr_`, `readarr_` or `prowlarr_`, in lower case (.NET lower-cases
the names the sources spell with capitals). Every script gets `EventType, InstanceName, ApplicationUrl`; the webhook's
`Health` is `HealthIssue` here. Test sends `EventType=Test`. The worker image carries `sh`, `bash`, `curl` and `jq`.

| Sonarr event | Variables (after the prefix) |
|---|---|
| All series events | `Series_{Id,Title,TitleSlug,Path,TvdbId,TvMazeId,TmdbId,ImdbId,Type,Year,OriginalCountry,OriginalLanguage,Genres,Tags}` |
| Grab | `Release_{EpisodeCount,SeasonNumber,EpisodeNumbers,AbsoluteEpisodeNumbers,EpisodeAirDates,EpisodeAirDatesUtc,EpisodeTitles,EpisodeOverviews,FinaleTypes,Title,Indexer,Size,Quality,QualityVersion,ReleaseGroup,IndexerFlags,CustomFormat,CustomFormatScore,ReleaseType}`, `Download_{Client,Client_Type,Id}` |
| Download | `IsUpgrade`, `EpisodeFile_{Id,EpisodeCount,RelativePath,Path,EpisodeIds,SeasonNumber,EpisodeNumbers,EpisodeAirDates,EpisodeAirDatesUtc,EpisodeTitles,EpisodeOverviews,FinaleTypes,Quality,QualityVersion,ReleaseGroup,SceneName,SourcePath,SourceFolder,CustomFormat,CustomFormatScore}`, `EpisodeFile_MediaInfo_{AudioChannels,AudioCodec,AudioLanguages,Languages,Height,Width,Subtitles,VideoCodec,VideoDynamicRangeType}`, `Download_{Client,Client_Type,Id}`, `Release_{Indexer,Size,Title,ReleaseType}`, `Deleted{RelativePaths,Paths,DateAdded,RecycleBinPaths}` |
| Import complete (`EventType=Download`) | `EpisodeFile_{Ids,Count,RelativePaths,Paths,EpisodeIds,SeasonNumber,EpisodeNumbers,EpisodeAirDates,EpisodeAirDatesUtc,EpisodeTitles,EpisodeOverviews,FinaleTypes,Qualities,QualityVersions,ReleaseGroups,SceneNames}`, `Download_{Client,Client_Type,Id}`, `Release_{Group,Quality,QualityVersion,Indexer,Size,Title,ReleaseType}`, `SourcePath, SourceFolder, DestinationPath, DestinationFolder` |
| Rename | `EpisodeFile_{Ids,RelativePaths,Paths,PreviousRelativePaths,PreviousPaths}` |
| EpisodeFileDelete | `EpisodeFile_{Id,EpisodeCount,RelativePath,Path,EpisodeIds,SeasonNumber,EpisodeNumbers,EpisodeAirDates,EpisodeAirDatesUtc,EpisodeTitles,EpisodeOverviews,Quality,QualityVersion,ReleaseGroup,SceneName,DeleteReason}` |
| ManualInteractionRequired | `Download_{Client,Client_Type,Id,Size,Title}` |

| Radarr event | Variables |
|---|---|
| Movie events | `Movie_{Id,Title,Year,OriginalLanguage,Genres,Tags,ImdbId,TmdbId}`; all but Grab add `Movie_Path`; Grab, Download, Rename add `Movie_{In_Cinemas_Date,Physical_Release_Date}`; Grab, Download, file delete, delete, manual add `Movie_Overview` |
| Grab | `Release_{Title,Indexer,Size,ReleaseGroup,Quality,QualityVersion,CustomFormat,CustomFormatScore}`, `IndexerFlags`, `Download_{Client,Client_Type,Id}` |
| Download | `IsUpgrade`, `MovieFile_{Id,RelativePath,Path,Quality,QualityVersion,ReleaseGroup,SceneName,SourcePath,SourceFolder,CustomFormat,CustomFormatScore}`, `MovieFile_MediaInfo_{…as series}`, `Download_{Client,Client_Type,Id}`, `Release_{Indexer,Size,Title}`, `Deleted{RelativePaths,Paths,DateAdded,RecycleBinPaths}` |
| Rename | `MovieFile_{Ids,RelativePaths,Paths,PreviousRelativePaths,PreviousPaths}` |
| MovieAdded | `Movie_AddMethod` |
| MovieFileDelete | `MovieFile_{Id,RelativePath,Path,Size,Quality,QualityVersion,ReleaseGroup,SceneName,DeleteReason}` |
| MovieDelete | `Movie_{DeletedFiles,Folder_Size}` |
| ManualInteractionRequired | `Download_{Client,Client_Type,Id,Size,Title}` |

| All applications | Variables |
|---|---|
| Health | `Health_Issue_{Level,Message,Type,Wiki}`; restored: `Health_Restored_{Level,Message,Type,Wiki}` |
| Update | `Update_{Message,NewVersion,PreviousVersion}` |
| SubtitleDownloaded (ours; series, movies) | The title variables, `Subtitle_{Language,Forced,Hi,Provider,Score,Path}` |

| Application | Variables |
|---|---|
| Lidarr | `Artist_{Id,Name,Title,Path,MBId,Type,Genres,Tags,DeletedFiles}`, `Album_{Id,Title,MBId,Overview,ReleaseDate}`, `AlbumRelease_MBId`, `Release_{AlbumCount,AlbumMBIds,AlbumOverviews,AlbumReleaseDates,AlbumTitles,Title,Indexer,IndexerFlags,Size,Quality,QualityVersion,ReleaseGroup,CustomFormat,CustomFormatScore}`, `TrackFile_{Id,Ids,Path,Paths,PreviousPaths,Quality,QualityVersion,ReleaseGroup,SceneName,TrackCount,TrackIds,TrackNumbers,TrackTitles}`, `AddedTrackPaths`, `Deleted{Paths,DateAdded}`, `Tags_{Diff,Scrubbed}`, `Download_{Client,Client_Type,Id}` |
| Readarr | `Author_{Id,Name,Path,GRId,GoodreadsId,DeletedFiles}`, `Book_{Id,Title,GRId,GoodreadsId,ReleaseDate,DeletedFiles}`, `BookFile_{Id,Path,Quality,QualityVersion,ReleaseGroup,SceneName,Edition_Id,Edition_Name,Edition_Asin,Edition_GoodreadsId}`, `Release_{BookCount,BookIds,BookReleaseDates,BookTitles,GRIds,Title,Indexer,IndexerFlags,Size,Quality,QualityVersion,ReleaseGroup}`, `AddedBookPaths`, `Delete_Reason`, `Deleted{Paths,DateAdded}`, `Tags_{Diff,Scrubbed}`, `Download_{Client,Client_Type,Id}` |
| Prowlarr | `Release_{Title,Indexer,IndexerFlags,Size,Categories,Genres,PublishDate}`, `Download_{Client,Client_Type,Id}`, `Host, Redirect, Source` |

Goodreads id variables carry the stored `goodreads_id` ([books.md](books.md)), empty when unknown.

**Request webhook (Seerr).** `jsonPayload` is a JSON template, default as Seerr's. Blocks `{{media}}`, `{{request}}`,
`{{issue}}`, `{{comment}}` become `media`, `request`, `issue`, `comment` and are null when absent; `{{extra}}` is a
list. `supportVariables` also substitutes into the URL. All variables:

| Group | Variables |
|---|---|
| Message | `notification_type`, `event`, `subject`, `message`, `image` |
| Recipient | `notifyuser_{username,email,avatar,settings_discordIds,settings_telegramChatId}` |
| Media | `media_{type,tmdbid,imdbid,tvdbid,status,status4k,jellyfinMediaId,plexRatingKey,plexRatingKey4k}` |
| Request | `request_id`, `requestedBy_{username,email,avatar,jellyfinUserId,settings_discordIds,settings_telegramChatId}` |
| Issue | `issue_{id,type,status}`, `reportedBy_{username,email,avatar,settings_discordIds,settings_telegramChatId}` |
| Comment | `comment_message`, `commentedBy_{username,email,avatar,settings_discordIds,settings_telegramChatId}` |

The first group and `media_type`, `media_tmdbid`, `request_id`, `requestedBy_username/email`,
`notifyuser_username/email` work today. `media_status4k` is always `UNKNOWN` and `media_plexRatingKey4k` empty (no 4K
libraries). Music and book requests send `media_type` `music` or `book` with the TMDB and TVDB ids empty.

### 3.6 Grabber, cross-seed, clean-up and subtitle notifications

Each process only writes events; the worker sends them.

**Grabber (autobrr).** Types: Discord, Notifiarr, Telegram, Pushover, Gotify, ntfy, LunaSea, Shoutrrr, Bark, Webhook.
Fields as autobrr (`token, apiKey, webhook, title, icon, username, host, password, channel, rooms, targets, devices,
priority, topic, sound, eventSounds, method, headers`). A filter can override which notifications and events it uses.
Payloads follow each `internal/notification/sender_*.go`. The `SLACK` type is declared by autobrr without a sender, so
it offers nothing to copy.

| autobrr event | Raised by ([grabber.md](grabber.md)) |
|---|---|
| `PUSH_APPROVED, PUSH_REJECTED, PUSH_ERROR` | `action.approved, action.rejected, action.error` |
| `IRC_DISCONNECTED, IRC_RECONNECTED, IRC_UNHEALTHY, IRC_HEALTHY` | `irc.*` |
| `LIST_REFRESH_SUCCESS, LIST_REFRESH_ERROR, FEED_REFRESH_SUCCESS, FEED_REFRESH_ERROR` | `list.*`, `feed.*` |
| `RELEASE_NEW` | `release.new` |
| `APP_UPDATE_AVAILABLE` | the update check ([platform.md](platform.md)) |
| `TEST` | the Test button |

**cross-seed.** `notificationWebhookUrls`: each a URL, or `{url, headers, payload}` with `{variable}` substitution.
POST `{title, body, extra, …payload}`; events `TEST` and `RESULTS` (`crossseed.injected` and failures). `extra`:
`event, name, infoHashes, trackers, source, result, paused, decisions, searchee {category, tags, trackers, length,
clientHost, infoHash, path, source}`. Variables: `source, performedAction, name, numTrackers, trackersListStr,
searcheeSource, decisions, trackers, result, paused, infoHashes`.

**Clean-up (qbit_manage).** A target (`notifiarr`, `apprise` or a URL) for `error`, `run_start`, `run_end` and each
function (`recheck, cat_update, tag_update, rem_unregistered, tag_tracker_error, rem_orphaned, tag_nohardlinks,
share_limits, cleanup_dirs`), fed by `maintenance.*` and `seeding.removed`. Apprise settings `api_url`, `notify_url`;
Notifiarr `apikey`, `instance`, sent to its qbitManage path as `modules/notifiarr.py` does. Payload
`function, title, body` plus that event's fields (`modules/webhooks.py`); more than the upstream group limit of
torrents are grouped by category, tag, tracker or status.

**Subtitles (Bazarr).** A list of Apprise notifiers (every Apprise service), each with `name`, `enabled`, `url`, and a
"do not notify manual actions" switch; settings and routes are in [subtitles.md](subtitles.md). On
`subtitle.downloaded` (and upgrades) the queue calls the subtitle container's `POST /notify` with title
`Bazarr notification` and body `Series (Year) - S01E02 - Episode title : message` or `Movie (Year) : message`
(`bazarr/app/notifier.py`). In `form://`, `xml://` and `json://` URLs, `{bazarr_…}` placeholders are URL-encoded and
replaced; unknown or empty ones become empty.

| Placeholder prefix | Keys |
|---|---|
| `bazarr_series_` | `tvdbId, alternativeTitles, audio_language, created_at_timestamp, ended, fanart, imdbId, lastAired, monitored, originalLanguage, overview, path, poster, profileId, seriesType, sonarrSeriesId, sortTitle, tags, title, tmdbId, updated_at_timestamp, year` |
| `bazarr_episode_` | `absoluteEpisode, audio_codec, audio_language, created_at_timestamp, episode, episode_file_id, ffprobe_cache, file_size, format, missing_subtitles_calculated, monitored, path, resolution, sceneName, season, sonarrEpisodeId, sonarrSeriesId, title, tvdbId, updated_at_timestamp, video_codec` |
| `bazarr_movie_` | `alternativeTitles, audio_codec, audio_language, created_at_timestamp, fanart, ffprobe_cache, file_size, format, imdbId, missing_subtitles_calculated, monitored, movie_file_id, originalLanguage, overview, path, poster, profileId, radarrId, resolution, sceneName, sortTitle, tags, title, tmdbId, updated_at_timestamp, video_codec, year` |

The `sonarr…Id` and `radarrId` keys carry our series, episode and movie ids.

## 4. Data

| Table | Columns |
|---|---|
| `connection` (exists, `0045`) | `id, name, implementation, movies, series, triggers, include_health_warnings, tags, settings`; add `music`, `books`, `indexer` |
| `connection_status` (new) | `connection_id`, `initial_failure`, `most_recent_failure`, `escalation_level`, `disabled_till` |
| `grabber_notification` (new) | `id, name, type, enabled, events[], settings` |
| `grabber_filter_notification` (new) | `filter_id`, `notification_id`, `events[]` |
| `subtitle_notifier` | [subtitles.md](subtitles.md) |
| `event`, `event_delivery` | As in the [pipeline design](download-pipeline.md); one delivery per consumer (`connect:<id>`, `notify:<agent>[:user]`, `grabber:<id>`, `webhook:<name>`, `subtitle:<name>`) |
| `user_push_subscription` (new) | `id`, `user_id`, `endpoint` (unique), `p256dh`, `auth`, `user_agent`, `created_at` |
| `user` | Existing notification columns (`0009`); add `pgp_key` |
| `settings.data.notifications` | Section 3.3, VAPID keys, cross-seed and clean-up webhooks |

Secrets (tokens, keys, passwords, webhook URLs) are encrypted in the database ([platform.md](platform.md)), returned
as `********`, and kept when the mask is sent back (#582).

## 5. API

| Routes | State |
|---|---|
| `GET,POST /api/v1/settings/notifications/{agent}`, `POST …/test` | Have |
| `GET /api/v1/settings/notifications/pushover/sounds`, `GET /api/v1/user/{id}/settings/notifications/pushover/sounds` | Partial |
| `GET,POST /api/v1/user/{id}/settings/notifications` | Have |
| `POST /api/v1/user/registerPushSubscription`, `GET /api/v1/user/{id}/pushSubscriptions`, `GET,DELETE /api/v1/user/{id}/pushSubscription/{endpoint}` | Build |
| `GET,POST /api/v1/settings/connect`, `PUT,DELETE …/{id}`, `GET …/schema`, `POST …/test`, `…/auth/start`, `…/auth/finish`, `…/plex/servers` | Have |
| `POST /api/v1/settings/connect/testall` | Build |
| `/sonarr/api/v3/notification` (also `/sonarr/api/v5`), `/radarr/api/v3/notification`: with `/{id}`, `/schema`, `/test`, `/testall`, `/action/{name}` | Build |
| The same under `/lidarr/api/v1/notification`, `/readarr/api/v1/notification`, `/readarr/audiobook/api/v1/notification`, `/prowlarr/api/v1/notification` | Build |
| `/autobrr/api/notification`, `/{id}`, `/test` | Build |

Each source API shows and edits the same connections, limited to its kind, with that application's payload shapes
([api-and-urls.md](api-and-urls.md) section 6). Seerr's notification settings routes are served with the rest of its
API under `/seerr/api/v1`.

## 6. Screens

| Page | Content |
|---|---|
| `/settings/notifications/{email,webpush,discord,gotify,ntfy,pushbullet,pushover,slack,telegram,webhook}` | Enable, options, type checkboxes, Save, Test |
| `/profile/settings/notifications/{email,webpush,discord,pushbullet,pushover,telegram}` and `/users/{id}/settings/notifications/…` | Personal address or token and types; Web Push lists devices with delete |
| `/settings/connect` (Sonarr's URL) | Cards per connection with status; add dialog lists providers; schema fields, advanced behind a toggle; kinds, triggers, tags; Test, Test all |
| Grabber settings > Notifications ([grabber.md](grabber.md)) | List, add, edit, test, events |
| Settings > Subtitles > Notifications ([subtitles.md](subtitles.md)) | Apprise notifiers: enable, URL, test |

Lists and connection status update live (server-sent events, [platform.md](platform.md)).

## 7. Jobs and events

| Consumer | Reads | Does |
|---|---|---|
| `notify` | `request.*`, `issue.*` | Section 3.1; each recipient delivered and retried on its own |
| `connect` | `download.*`, `media.*` (added, renamed, file added and removed, removed), `artist.*`, `album.*`, `author.*`, `book.*`, `track.retagged`, `subtitle.downloaded`, `health.*`, `application.updated` | Section 3.4 |
| `grabber`, `webhook`, `subtitle` | grabber, cross-seed, clean-up and subtitle events | Section 3.6 |

One queue, with the retry schedule of [platform.md](platform.md) section 3.6. A send has a 30 second limit; a script
10 minutes. A slow receiver never delays another. Sends use the global proxy and certificate settings. Delivery logs
never contain tokens or webhook URLs.

## 8. Acceptance tests

| # | Test |
|---|---|
| 1 | Each row of 3.1: exact recipients, with the actor excluded |
| 2 | No types selected: nothing is sent (#692) |
| 3 | Kill the worker between event and send: delivered after restart, once per recipient |
| 4 | Each agent, provider and grabber type: the recorded request matches a golden file |
| 5 | Seerr's default webhook template renders every variable; every variable of 3.5 has a value in at least one test |
| 6 | Each application's webhook for each event matches the upstream shape field by field |
| 7 | Sample custom scripts for all five prefixes run unchanged for every event |
| 8 | Notifiarr compatibility: with a real key, a grab and an import from each application appear in Notifiarr |
| 9 | A tagged connection ignores untagged titles; a kind switched off is silent |
| 10 | A dead connection backs off, raises a health warning, recovers; Test all reports it |
| 11 | Web Push: subscribe in a browser, approve a request, the notification arrives and its link opens the title |
| 12 | A Sonarr client lists and tests connections through `/sonarr/api/v3/notification` |
| 13 | A subtitle download notifies each Apprise URL with every placeholder filled and encoded; fires `onSubtitleDownloaded` |
| 14 | Secrets never appear in API responses or logs, and are not plain text in the database |

## 9. To decide or verify

User decisions: none.

Verify before building: Notifiarr accepts payloads from Castrarium (test 8); Goodreads API calls still work with
existing keys ([books.md](books.md)); Trakt device-code sign-in with a user-registered app.
