# Changelog

Short notes per release. Each release opens with a short What's new summary, followed by the details. Each release's assets, checksums and how to verify them are on its GitHub release page.

## Unreleased

### What's new

- lootarr waits for your storage: when a library, download or peer folder is unmounted or stops answering, it pauses the downloads that need it, holds everything that would touch the files, and goes on by itself once the folder is back.
- You always know what is going on: System status names the folder and the reason, and you get one notification when it goes away and one when it returns.

### Details

- **Watching storage.** Every 30 seconds lootarr looks at the root folders, the folders your download clients save to and the peer staging folder. A folder counts as away when it is missing, reports an I/O error or a stale handle, does not answer within a few seconds, is no longer mounted, or is empty although lootarr has files on record there. A new empty library and a disk that comes back under another device number are fine. A file named `.lootarr-here` in a folder says it is the right one.
- **While a folder is away.** Imports, peer transfers, library scans, file checks, deletions, automatic searches and grabs for the affected media kinds wait. Downloads keep their state: nothing is marked failed, blocklisted, retried or rotated because storage is away. Kinds whose folders are there carry on.
- **Paused downloads.** The affected downloads are paused in the client, and lootarr remembers exactly which ones it paused, also across a restart. After the folder has been back for two minutes (longer when it keeps coming and going) it resumes those and only those; downloads you paused stay paused. A client that cannot be reached is asked again.
- **Starting without storage.** lootarr starts, serves the web UI and its health endpoints, and waits.
- **Setting.** `import.waitForStorage` (on by default) turns the waiting off. See [docs/library.md](docs/library.md).
- **Download client modules.** Transmission and rTorrent modules 1.2.0 report which downloads are paused; downloads of a module that cannot tell are left running.
- **API.** A request that needs a folder that is away answers 503 with the code `storage_away` and the folder's name.

## v0.17.0

### What's new

- Books are here: keep an ebook and audiobook library, follow authors, add a book by its ISBN, and let lootarr find, download and file each one.
- Your download client stays tidy: finished and repeat downloads leave once their seeding is done, every magnet is kept so a lost file can be fetched again, and stuck or unknown downloads say why and join your library in a few clicks.
- Run more from the web UI: set up download clients, notifications, media servers and metadata providers in Settings, see and undo what each automatic clean-up did, bring back replaced files, follow the log and back up with one click.
- Find and plan with ease: search every indexer at once, see which items can still get better and what arrives this week (also in your phone's calendar), get quality profiles made for the screens and speakers you watch on, and let linked lootarr instances fill each other's gaps.
- The Telegram bot feels quicker and clearer: it shows at once that it is on it, answers without waiting for slow services, lists numbered results with ratings and genres, and links straight to fixes when something needs a look.

### Details

- **Torrent archive.** lootarr keeps a record of every torrent it sees in a supported download client (qBittorrent today): its magnet, trackers, name, size, files and category, and its `.torrent` file so a re-added torrent starts at once. The first sync stores the whole client; records outlive the torrent and are removed only by Forget. Private torrents' magnets and `.torrent` files are encrypted. Activity › Torrents › Archive lists them, copies a magnet and re-adds a release; the queue detail and the bot's download card (🧲 Magnet) copy a download's magnet.
- **Removal after import.** An imported download leaves its client within one sync of the client stopping it, or once it has waited in the client's seeding queue longer than the client's seeding-time limit; failed downloads leave with their unfinished files. Downloads still seeding, on hold, not fully imported, in a keep-seeding category (`lan` and `lootarr-share` by default) or of a shadow or disabled media kind stay. Each removal is in the download's history, on the bot's card and in the log. Settings: `automation.torrentLifecycle`, per client `autoRemove`, `keepSeeding` and `seedQueueLimit`.
- **Library files are safe.** Before deleting anything lootarr compares each torrent file with the library: a file the library uses (hardlinked import or the same path) stays and only the torrent goes; a separate copy is deleted; a torrent whose content is not in the library stays. Extras (`.nfo`, samples, artwork) go with the torrent. Nothing under a root folder is ever deleted. A Remove with "delete files" on an imported download follows the same rule. The removal plan is saved first, so a restart finishes it.
- **Cleanup.** Activity › Torrents › Cleanup and `/cleanup` in the bot group the client's backlog (imported and stopped, given up, stuck and not grabbed, finished and not grabbed) with counts and sizes; confirming a group removes exactly the number you saw, after storing missing magnets, and lists the result per torrent. Torrents lootarr did not grab leave only this way.
- **Repeat downloads.** A finished torrent in a media category whose import was skipped as no upgrade, or that an older app grabbed, leaves the client with its files when the library already holds every item it names inside the item's quality profile and the profile would not take it as an upgrade (quality not allowed, over the profile's size limit, cutoff met or not better). Files the library or another torrent uses stay; names that match no item or several, library files outside their profile and torrents still owing seeding (`seedRules` per tracker; private torrents without a rule wait for the client to stop them) stay. Each removal is in history with its reason. Activity › Torrents › Repeats and `GET /api/v1/torrents/redundant` show what the rule would do without removing anything. Per client `removeRedundant` (on by default) switches it off.
- **Re-download offers.** When the file check finds an imported library file missing, lootarr offers to download its release again from the stored magnet (Activity › Torrents › Offers, a notification, a bot message with Re-download and Dismiss) and starts only when you accept.
- **Assistant tools.** `list_torrent_archive`, `get_torrent`, `torrent_cleanup`, `confirm_torrent_cleanup`, `redownload_release`, `list_redownload_offers` and `answer_redownload_offer`; `get_download` names the download's torrent and its removal.
- **API.** `/api/v1/torrents` (archive, `.torrent` download, forget, cleanup, offers, re-download); queue detail and download client views carry the torrent and the lifecycle settings. qBittorrent reports magnets, seeding phase and completion time and exports `.torrent` files.
- **Activity › Automation.** The Rules tab lists every rule with what it does, its mode and where that comes from (managed by config, set here, set by migration or default), its cap, its last run with what it found, when it runs next or the event it waits for, and its actions in the last 24 hours; a rule opens to its recent runs. The Actions tab lists every candidate every run recorded, filtered by rule, outcome, status and time in the address, with the evidence of each (thresholds crossed, what the rule saw, what it did, links to the download, item and run) and Undo while the 30-day window is open. Each run has its own page. Everything follows live events; nothing polls.
- **Modes and Run now.** A rule's mode can be set from the screen (switching to live asks first) and put back to the default; the config still wins and the screen shows where it sets the mode. Rules run by a job have Run now.
- **Settings › Automation.** The rules with their modes and the effective automation settings with the lock where the config sets them.
- **Dashboard.** A "Rule actions, 24 h" tile links to those actions.
- **Undo.** A refused undo says why (nothing to undo, already undone, not reversible, the 30-day window closed, the rule is gone); a rule whose undo meets a changed state answers with its reason. History records who undid an action.
- **API.** `GET /api/v1/rules`, `PUT|DELETE /api/v1/rules/{id}/mode`, `POST /api/v1/rules/{id}/run`, `GET /api/v1/rules/runs` and `/runs/{id}`, filters `rule`, `classification`, `status`, `run` and `since` on `GET /api/v1/rules/actions`, and `GET /api/v1/config/effective?section=`. `rule.acted` and `rule.run_completed` events carry `runId`.
- **Log.** The rule runner logs every run, action, failure, undo, mode change and Run now. Guide: `docs/automation.md`.
- **Tasks.** A job lists its next run from the moment lootarr starts, before its first run.
- **Cutoff unmet.** Wanted › Cutoff unmet lists the movies, episodes and albums whose file is below their profile's cutoff, with the quality and score each has and the ones it works towards, when it was last searched and what that search found. Search the ones you select or the whole list. `GET /api/v1/wanted/cutoff`, `/wanted/cutoff/episodes` and `/wanted/cutoff/albums` page them, and `GET /api/v1/wanted/summary` counts each enabled kind's missing and cutoff-unmet items with its mode and the backlog budget.
- **Search all within the budget.** Search all on Missing and Cutoff unmet covers every item of the list, runs four searches at a time and asks first only when the list is larger than one backlog run (30 items), stating the count and about how many hours the backlog would need.
- **Profiles that stop upgrading.** An item whose quality profile has upgrades switched off is complete once it has a file: it leaves the cutoff list, the assistant's `list_wanted` and the hourly backlog, which now spends its searches on releases it can grab.
- **Calendar.** Wanted › Calendar shows the monitored episodes airing and the monitored movies' release dates by week, month or agenda (agenda on phones), each marked Wanted, Queued, On disk or Not available yet, and turns Queued as soon as a release is grabbed. View, period and kinds live in the address; `t` jumps to today and the arrow keys step. Movie releases are all-day events on their date in every time zone. `GET /api/v1/calendar?from=&to=` reads a window of up to 62 days.
- **Calendar feed.** `/feed/calendar.ics` serves the past week and the next four as iCalendar for calendar apps. Subscribe on the Calendar screen copies its address, which carries the read-only assistant key; rotating or revoking that key ends every subscription. `docs/calendar-feed.md` explains it.
- **Recycle area and unmapped files.** Library › Recycle area lists the files an upgrade or a deleted item moved aside, with the reason, size, expiry (or "Kept" while the purge is in dry-run) and availability. Restore puts a file back as its item's current file, at any time while it is there, after a confirm when another file stands in its place; Purge now deletes the selected files after a confirm with their count and size. Library › Unmapped files lists the media files in your root folders that no item holds, found by a scan every 12 hours and on demand that reads names only, each with up to three suggestions and how sure lootarr is. Adopt links files in place without moving or renaming them and without notifications; Ignore hides files from later scans. The new setting `import.scanInterval` sets the schedule (`0` scans only on demand). See [docs/library.md](docs/library.md).
- **Receipt and progress.** Every command and button press is acknowledged before its work starts: a pressed button stops spinning and the chat shows the bot typing. Work still running after a second gets a ⏳ message (a command), which the answer then replaces, or turns the pressed message's buttons into one ⏳ (a press) until the result replaces them; typing is repeated every four seconds. Work stopped after a minute, or that fails, ends in a ❌ line, and the pressed message gets its own buttons back. Character art uses ◷ and ✗.
- **Chat-bot modules.** A new optional operation, `chat_feedback`, tells a module how an update is getting on (received, working, done, failed) and which keyboard to show on a message; button updates carry the pressed message's keyboard. Modules without it keep working: presses are still acknowledged first. Telegram module 0.5.0 maps it to callback answers, the typing action and keyboard edits.
- **Message previews.** The Telegram messages section shows the placeholder, the busy keyboard and the failure lines in both mark families, with a decisions entry.
- **Bot search results.** Results are a numbered list in the message, each line with the kind, a 🏠 when lootarr already has it, the name and year, the rating, up to two genres and the surnames of up to two directors (movies) or creators (series); music shows its genres. Facts a provider does not know are left out. The buttons are the numbers alone, four to a row, eight results a page.
- **Bot cards.** Every movie, series, artist, album and season card has one subtitle line, year · type · how much there is (`2010 · Album · 11 tracks`), then its rating, genres and the people who made it.
- **Bot status rows** open with the status mark, then the kind, so the marks line up under the summary. `/help` lists each command on its own line with what it does on the next, a paragraph each.
- **Assistant tools.** `find_media` matches carry `genres`, `rating`, `directors` and `creators` where the metadata provider knows them; `get_media_details` returns `directors` and `creators`.
- **Free search.** Search › Releases asks every indexer (or the ones you pick) at once, narrowed by kind and category, and streams each indexer's progress and its releases as they arrive. A release several indexers return shows once, with every indexer named. Each indexer keeps its own time budget, query limit and rate-limit wait; one that is switched off, not running, serves none of the kind's categories or has used its query limit up is listed with the reason and, where it applies, when it can be asked again. Each indexer adds at most 500 releases and a search at most 3 000; the screen says when it shows only the first ones. The query lives in the page link, so a search can be shared or repeated. `/` jumps to the search box.
- **Grab for a library item.** Grab on a result (or `Ctrl/Cmd+Enter`, `Space` for the reasons first) opens a dialog with the library item the release title names already chosen; pick another item or add a missing one. The dialog shows what automation decides for that item before anything is sent: an accepted release grabs at once, a rejected one can be grabbed anyway with every overridden reason named (blocklist and permanent rules ask to confirm), and a failed safety rule offers no grab. A kind in shadow mode records the grab in History. Results are kept for an hour (the last two searches); after that the dialog asks to search again. Books can be searched; grabbing a book from Search comes later.
- **Parse tester.** Search › Parse tester reads up to 50 titles, one per line, as you type: the fields recognised and the ones the title does not say, the quality or audio quality, the music reading of an album title, which custom formats match, and how the title scores in each profile of its kind (format score, quality allowed, cutoff met, rejected or below the minimum), with the same rules automation applies. The format test now also answers each title's quality, audio quality and music reading.
- **Show parse.** Every release in a movie's, series' or album's release list and every free-search result has a Show parse link that opens the parse tester with its title.
- **Logs.** A free search logs one line with its counts, kind and timing when it ends (or when it is cancelled); the search text is logged at debug level only. Free search runs only while the screen asks: nothing runs in the background.
- **Log file.** lootarr writes its log to `logs/lootarr.log` in the data folder as well as to the console, starts a new file at `log.fileSize` (10 MiB) and keeps `log.files` files (3); `log.files: 0` writes none. A log folder that cannot be written shows as failing in System › Health while the console keeps logging. Rotations log `log file rotated`.
- **System › Logs.** The newest `log.recentLines` lines (10,000, within 4 MiB) with level, module and text filters kept in the address, a download of the whole log file, and a live tail while the page is open: lines arrive within a second, batched per frame, Pause (or Space) counts what came in, and a reconnect fills the gap. `GET /api/v1/system/logs`, `/system/logs/stream` and `/system/logs/file`.
- **Backups.** One `.tar.gz` archive holds a consistent copy of the database, the secret key and a manifest with the version, schema and checksum. Archives are written by hand (Back up now, `lootarr backup`, also beside a running server) and on a schedule: `data.backups.interval` (weekly) and `data.backups.keep` (4 scheduled ones kept; manual, before-restore and before-migration archives stay until deleted). A backup checks free space first and reports progress, its outcome in History and its state in System › Health.
- **System › Backups.** Archives newest first with kind, size and version; download (asks first, needs a signed-in session or the API key), delete and restore; the schedule with its config keys. `GET|POST /api/v1/system/backups`, `GET|DELETE /api/v1/system/backups/{name}`.
- **Restore.** Restore on next start checks the archive, keeps the current data as a before-restore archive and starts on the restored data, upgrading an older schema; a damaged or newer archive leaves the data untouched and says why. The outcome is in History and System › About. `lootarr restore <archive>` restores at once while lootarr is stopped. `POST /api/v1/system/backups/{name}/restore`, `GET|DELETE /api/v1/system/backups/restore`.
- **Docs.** `docs/backups-and-logs.md` covers where logs and archives live, what an archive holds and how to restore one.
- **Configuration file watching.** An edit saved in the first moments after start-up is now picked up; before, it could go unnoticed until the next edit.
- **Chat bots keep their own pace.** Rate-limit learning no longer applies to chat-bot instances. A single "too many requests" from the chat platform (a limit on one chat) used to be learned as a pace for every request of the bot, long polls included, and kept across restarts, so each reply and button press then waited 25 s or more. A chat bot now waits only for the delay the platform names; a pace learned for it before is set aside.
- **Next command without a pause.** The poller asks for the next updates as soon as it has handled new ones; the one-second minimum between polls now applies only to an empty answer that came back early.
- **Searches across kinds side by side.** `find_media` looks up movies, series and music at the same time, so a search takes as long as the slowest provider instead of all of them in turn.
- **Bounded lookups in the chat.** The bot gives a search or a details page 12 s at the metadata providers; a kind whose provider has not answered by then is listed as not answering in time and the other results are shown.
- **Settings sections.** Settings gains Download clients, Connections, Metadata, Import & naming and Configuration. Each shows the value that runs and where it comes from; objects from the config file are locked and say where to change them.
- **Editing with a test first.** Objects added in Settings are checked and tested before they are saved, with "Save anyway" when the test fails. Secrets are write-only. When the config file later defines the same key, its entry runs and the saved copy waits until the entry is removed. A download client with downloads in progress stays until they finish.
- **Download client page.** Version, free space, speed and categories per media kind, with pause and resume, speed limits and alternative speed, and the client's torrent lifecycle settings.
- **Connections.** Notifications show the events they receive and send a test message; media servers can be tested; chat bots are listed with their health.
- **Import & naming.** The naming templates of each enabled media kind with live examples, and how imports place files and use the recycle folder.
- **Configuration.** The config source, the last apply with its outcome, and the export as YAML or environment variables. The export now includes everything added in the web UI (indexers too), with secrets as references, so a setup made in the UI moves into a config file.
- **History.** Each change made in Settings is recorded with the changed field names; each config apply, at start and on every file change, is recorded with its outcome.
- **Health links.** "Open settings" on a failing download client, connection or metadata provider opens its own page.
- **Client version.** qBittorrent clients report their full version.
- **Public address.** New setting `server.publicUrl` (`LOOTARR_SERVER_PUBLICURL`): the address people open lootarr at, sub-path included; empty by default. Settings › General shows it. `get_health` returns `link`, the web UI's health page, when it is set.
- **Health message.** Problems are numbered; a message that lists any ends with "Open System › Health" when the public address is set. Each download client, indexer and root folder problem gets a 🔄 button with its number (four a row, at most eight) that tests the client or indexer again or checks the root folders again; the press is acknowledged at once and the message becomes the result (fixed, or still failing and why) above the health read again. A rate-limited indexer gets no button while its wait runs, and a download client setting to change gets none. Root folders are no longer listed twice.
- **Assistant tools.** `test_indexer` (the same test as Settings › Indexers, refused while the indexer waits out a rate limit) and `check_root_folders`; `test_downloader` takes a `reason`. All three need only read scope and every call, also from a chat bot, is kept in History with its reason.
- **Books.** A new book media kind (`mediaKinds.book`, off by default) with authors, works and one wanted entry per work and format; turning it on or off at run time starts or stops everything books need, and nothing runs while it is off. The web UI gains Library › Books (authors with per-format progress, mass editing), author and work pages (works by year or series, per-format wanting, editions, files in part order, interactive search), an add dialog for an author or a single book by title or ISBN, and Settings › Book metadata.
- **Memory with books on.** The list of wanted books takes about 0.1 MiB for 10,000 entries.
- **Open Library.** The built-in `openlibrary` metadata plugin reads authors, works, editions and covers at one request per second, refreshes every 30 days by default, and keeps the library usable while it does not answer.
- **Searching.** Wanted ebooks and audiobooks are searched by author and title on Torznab book categories (7000, and 3030 for audiobooks), ranked with the built-in `ebook` (EPUB cutoff) and `audiobook` (M4B cutoff) profiles, with nice indexing bundles per author.
- **Importing.** Downloads are matched to their book by ISBN or ASIN in the files, then EPUB, MOBI and audio tags, then names; a sure match is filed as `Author/Title (Year)/Author - Title` with numbered parts for audiobook chapters, and an unsure or different book waits in a manual import that shows the candidates and lets you order the parts.
- **Assistant.** `request_book` asks for an ebook, an audiobook or both by title or ISBN, and status and cancel follow book requests.
- **Federation backfill.** Every wanted movie, episode or album (monitored, no file) of a kind shared with a peer is asked of that peer, and fetched from it when it holds files your profile accepts; searches cover the rest. Existing gaps go first after an upgrade or a newly shared kind, items that arrive later follow within the hour (or at once when they arrive from the peer), a unit the peer lacks is asked again after 6 hours. Per peer `fallback.held` (`automatic` by default, `off` leaves everything to searches).
- **Kinds shared live.** Adding a kind to a peer in the configuration shares your existing library of that kind at once; no restart needed.
- **Peer transfers wait their turn.** `federation.transfers.maxDownloads` (default 2) caps the transfers from peers running at once; the others wait queued. A transfer starts only when the staging folder has room for what it still needs plus a tenth (at least 1 GiB) and otherwise waits queued with the reason, keeping what it fetched.
- **Backfill speed.** System › Federation › Backfill lists each peer and kind with items and data done and left (estimated until every item was asked for), the speed since the start and over the last hour, the expected finish and, once done, when it finished and how long it took. The clock starts the first time a peer backfills a kind; Restart sets it to now. API: `GET /api/v1/federation/experiments`, `POST /api/v1/federation/experiments` with `{"peer", "kind"}`. Guide: `docs/federation.md`.
- **Finished downloads are noticed.** A release grabbed at the moment the queue became empty could switch polling off, and its download then stayed "queued" until the Queue was opened, another grab or the six-hourly check. Polling now stays on.
- **Downloads in another category.** The queue finds lootarr's downloads by their id when they are no longer in the category they were sent with (moved by hand, moved with the Queue's category action, or filed under an earlier app's category). Before, such a download was marked as removed in the client after a few minutes and never imported. Only lootarr's own downloads are followed; the client's other downloads are left alone, and a failed listing marks nothing removed.
- **Why it is stuck.** Each download in `GET /api/v1/queue` carries an `attention` reason when lootarr will not process it on its own: its media kind is in shadow mode or off, it is not linked to a library item, it sits in another category than lootarr uses for its kind, or its import is blocked. The Queue shows the reason under the title and counts the downloads that need you.
- **Assign.** `GET /api/v1/queue/{id}/assign` lists the kinds with the client category each files into, what the release name says, and library matches (named by the release, or found by a search; a series with the episodes the name covers). `POST /api/v1/queue/assign` files downloads under the kind's category in their client, links them to the chosen items and hands finished ones to the import; `dryRun` previews, `unlinked` re-files only. A match the release name does not name, or several matches, waits for an explicit confirmation. Nothing moves files except the normal import. Each assignment is logged and recorded in History as `download.assigned`.
- **Downloads lootarr does not track.** `GET /api/v1/queue/untracked` lists what the download clients hold that lootarr has no record of, with why nothing imports it. `GET|POST /api/v1/downloaders/{key}/torrents/{id}/adopt` reads the same choices and adopts one: lootarr moves it into the kind's category, records it as its own download linked to the picked library items (or the one item its name names) and imports it once it is complete. Without a unique match and without picked items the answer is 422 `no_match` with the candidates, and nothing changes. The Queue lists these downloads under "Not tracked by lootarr" with an Assign action.
- **Web UI.** "Assign…" on a stuck row or card opens a dialog with the kind, the suggested match, a library search and an episode picker for series; errors and confirmations show inline. "Assign N…" on a selection previews and applies one kind to all, and offers a review for any that need a choice.
- **Playback places.** The direct-play profiles module now asks for a place's screen, box, player app and sound system, each from a list or entered by hand, and shows what follows before it creates anything ("4K releases are skipped: your screen shows up to 1080p", "Dolby TrueHD and DTS play after Plex converts the sound; releases with Dolby Digital are preferred"). MKV files and sound formats the box cannot play are kept when Plex or Jellyfin repackages or converts them on your server, with a penalty so a release that plays directly wins; surround and Dolby Atmos get a bonus when your sound system plays them. Places without a screen, app or sound system work as before. Device data 2026.12.1 adds screens, player apps and sound systems (HomePod, soundbars, AV receivers). See the module's README.
- **Size limits per profile.** A profile can carry its own most GB per movie and per episode (season packs count per episode); a release over it is refused with "(your limit)" in the reason. Plugins declare them as `ceilings` (docs/plugins.md).
- **Upgrade policy.** A place's profiles upgrade until good enough, keep improving or never.
- **Files above a profile stay.** A file whose quality is above everything its profile allows (a 4K file in a 1080p profile) is no longer "upgraded" down; it stays until you choose to replace it. The new rule `overlimits`, which replaces files above your profile's limits (dry run by default, at most five a run, daily), lists such files and files over the profile's size limit; in live mode it marks each one and searches for a release that fits, and Undo clears the mark.
- **Plugin settings.** A field can be shown only while an earlier choice has a given value (`visibleWhen`); a required field that is hidden is not required. A module may declare up to 80 settings.
- **Screen stories.** A story harness mounts the shipped screens with an in-memory API, so each story picks data, empty, still loading or a server error through its fixtures. New page stories: Dashboard (also with one region failing or still loading), Activity › Blocklist, Wanted › Missing TV and music, System › Tasks, Migration and About, each light and dark at 1280, 1160 and 375 px.
- **Narrow desktop width.** A 1160 px viewport joins the phone and desktop ones; every page story gains narrow light and dark variants.
- **Chat preview.** The chat view widget has its own story: a picture message, a text-only one and one with long titles and button labels.
- **Tests.** Tests no longer depend on machine speed: waits allow for a busy machine, plugin modules compile once per machine, and a stalled end-to-end run names the events it saw.
- **Development.** `just test flaky <package> [n]` runs a package's tests n times and lists every test that failed in any run. `just test go`, `full` and `flaky` take turns on one machine (one shared lock) and allow 900 s, as CI does; `just test go` runs at most a few packages at once and runs a package that only timed out again on its own before it counts as failed. The rootless Podman check and the deployment samples run nightly until they pass reliably; Dependabot pull requests skip the dependency review step their token cannot run.
- **Binary size.** The size limit for the lootarr binary is now 36 MiB, up from 30 MiB, to make room for this release's features.
- **Security.** Go 1.27.5 and `golang.org/x/net` 0.64.0 fix two HTTP/2 denial-of-service issues (GO-2026-7052 and the standard library's HTTP/2 client).

## v0.16.1

### What's new

- Adding or updating a plugin module now shows in the log, so a module that fails to install or stops a start is easy to spot.

### Details

- **Module drop-ins.** A module copied into the plugins folder is installed before the configuration is read; that install now logs `plugin module drop-in installing` before it compiles, then `plugin module installed` with the plugin id and version, or `plugin module drop-in refused` with the reason. Before, these lines went nowhere, so a start that ran out of memory while compiling a new module left an empty log.

## v0.16.0

### What's new

- Check what you add from Telegram: picking a search result opens its page with the poster or cover, year, rating and genres before anything is downloaded.
- Browse a series by season and an artist by album, then download all of it, one season, a few episodes you tick or a single album.
- Every result in the list links to IMDb, TMDB or MusicBrainz, so you can confirm it is the one you meant.
- The quality question comes last, after you press Download.
- See your downloads at a glance in Telegram: a tidy list with progress bars, short codes and time left, and a card per download to pause, resume, prioritise or remove it.

### Details

- **Browse views.** `/search`, `/movie`, `/tv` and `/music` list results five a page as buttons "Title (Year)", each with a link to its page for checking. A result opens in the same message as its own view with its picture: a movie with rating, runtime, genres and overview; a series with its seasons (six a page) and Download all; a season with when it aired, its episodes and rating, Download season and an episode picker (☐/☑, All, None, paging); an artist with its albums (studio albums first, six a page) and Download all; an album with its cover, year, type, genres, MusicBrainz rating and track count. Back goes one level up without searching again.
- **Adding.** Download wants exactly the part chosen (everything, one season, the ticked episodes, one album) and starts a search; a new item asks for its quality profile only after Download, when its kind has more than one. An item already in lootarr says so.
- **Pictures.** Posters and covers come from lootarr's artwork cache and are uploaded with the message; when one cannot be read the view arrives as text with the same buttons. Telegram module 0.3.0 sends photos with captions (within Telegram's 1024-character caption limit), link buttons, and edits a message between text and picture in place.
- **Assistant tools.** `get_media_details` describes a movie, a series, a season, an artist or an album (ratings, genres, seasons, albums, pictures and a page link); `find_media` results carry their verify link.
- **Metadata.** TMDB ratings for movies, series and seasons, season summaries, and MusicBrainz release groups with ratings, genres and track counts.
- **Download lines.** Every download reads as one line in `/status`, pickers, the priority views and the card, the fixed-width parts first so a list reads as a table: kind, status, a five-step progress bar, the handle (a short code; `····` for a torrent lootarr did not grab), the name in one format, then time left and speed. Time left shows the two largest units with hours and minutes in two digits (`2w 01m`, `09h 05m`, `<1m`). The `/status` summary is marks and counts in a fixed order (`🌱 2 · 🟢 31 · 🟠 12 · ⚪ 45 · 🏁 599 · ❌ 1 · 3 other`) with the total speeds; `/help` is the legend.
- **Handles.** Every download lootarr grabs gets a short handle, also for downloads recorded before. `/info`, `/pause`, `/resume` and `/prioritise` take a handle and act at once; text lists the matching downloads to pick from, five a page. `list_client_torrents` filters by handle, ids, text, managed and paused, and carries lootarr's id, handle, paused state, name and picture.
- **Download card.** `/info HANDLE`, the **ℹ️ handle** buttons under `/status` (four a row) and every Open in the priority views open one card: the line, release name, quality, size and done, client and queue position, seeders and peers, speeds and time left, ratio, when it was added and last active, and notes (prioritised, on hold, a client lootarr cannot reach). Buttons: Pause or Resume, Prioritise or the priority's own buttons, Remove (keep or delete the data, two minutes) and ‹ Back to where it was opened. With a poster or cover the card is a photo with a caption.
- **Marks.** One vocabulary of marks for every message, notification and button, in emoji or character art (the Telegram module's new **Message marks** setting, `marks`; module 0.4.0). Lists page with « Previous and Next », Back is ‹ Back, and errors, refusals and waits open with their mark.
- **Message previews.** The component library has a Telegram messages section that renders every bot message type in both mark families from the same samples the tests check, against Telegram's text, caption and button limits, with pages for the design decisions and the vocabulary.

## v0.15.1

### What's new

- Linked lootarr servers share their download tips again, so a release one server found helps the other grab the same item without a full search.
- Up-to-date building blocks: newer Node, Svelte and Vite for the web interface, and a newer crypto library.

### Details

- **Federation hints.** A download hint now carries the quality's id (`flac-24`, `bluray-1080p`), the form peers accept as a hint key. Hints used to carry the quality's display name, which every node refused when it stored or received the hint, so no hint was ever published. A grab whose quality is no known rung publishes no hint.
- **Packages.** The AUR package hashes match the systemd files again, the Arch package declares the license as `LicenseRef-PolyForm-Strict-1.0.0`, and the Homebrew formula marks it as a license without an SPDX id.
- **Dependencies.** Node 26.14 for the UI build image and the pinned toolchain, Svelte 5.60.2, Vite 8.4.1, `@sveltejs/vite-plugin-svelte` 7.3.3, `golang.org/x/crypto` 0.60.0 and `actions/setup-node` 7.2.0.

## v0.15.0

### What's new

- Put the download you are waiting for first: prioritise a torrent from the Telegram bot and lootarr keeps it at the top of your download client.
- When a prioritised download runs out of seeders, lootarr finds a better-seeded copy on its own and keeps whichever finishes first.
- Still stuck? The bot offers a lower quality with one tap, or lets you pick another release from a short list.
- Assistants can prioritise and rescue downloads too, with six new tools.
- lootarr is now source-available under the PolyForm Strict License; earlier releases keep their AGPL-3.0 license.

### Details

- **Prioritised downloads.** A torrent lootarr grabbed for a movie, an episode, a season pack or an album can be prioritised: the queue rotation pins it on top of its client's queue (the latest pin first) and never downplays, parks or gives it up while it is prioritised. At most `automation.priority.max` downloads (default 3, 1–10) are prioritised at once. Usenet, books, finished downloads, held items and kinds that are not active cannot be prioritised.
- **Starved clock.** A minute watch, on only while something is prioritised, measures each one while its client runs it: no connected seeder for 10 minutes (a successful tracker scrape under 30 minutes old that shows seeders resets it), or under 2 KiB/s after 20 minutes (40 for a magnet without metadata), is starved. A download the client has not run for an hour is reported once. Prioritising scrapes the trackers at once, and a silent public torrent is scraped again every 30 minutes.
- **The rescue ladder.** Starved, lootarr searches the unit once anew and grabs the accepted release of the same shape and quality or better with the most seeders (more than the current one) as a replacement; if the client refuses it, the next one is tried once. The old download moves to the bottom of the queue and both race: the first import wins and the others are removed with their files (no blocklist, no new search). Starved again, or with nothing better, it offers up to four lower qualities with their best seeders; taking one grabs that release with the downgrade recorded on its decision. Starved again, declined or with nothing lower, it lists up to 50 other releases (grabbable first, then by seeders) for a pick by hand: one covering everything the download holds replaces it, one covering part of it is grabbed and prioritised beside it, a release set aside needs a confirmation and an unsafe one is shown without a Grab button. A list nobody picks from ends the priority after 7 days.
- **Polite searches.** A rescue sends at most one search per step, one per item per 30 minutes and six per hour over all priorities; Search again beyond that answers when it may run, Wider releases and later steps reuse the stored answers. A search whose indexers are all unreachable is queued and retried after 30 minutes.
- **Restarts.** A replacement grab is saved before it is sent. After a restart it is adopted when it reached lootarr's queue, recorded when only the download client holds it, and sent once when nobody has it. Priorities and racing groups survive restarts; the clocks restart without counting the downtime.
- **Telegram.** `/priority [text]` (alias `/prio`) lists the prioritised downloads and lootarr's unfinished torrents, five a page, filtered by the text; a download's card shows its progress, speed, seeders (connected and scraped), queue position and rescue step, with Prioritise, Other releases and Stop. Every rung arrives as a message in the chat that prioritised it (in every allowed chat when an assistant did): started, switched, the lower-quality question (one press uses it up, valid for 24 hours), the release list, a queued search and the end. `/help` and `/start` list the command.
- **Assistant tools.** `list_priorities` (the priorities and their limit, a download's card, a page of unfinished torrents), `prioritize_download`, `stop_priority`, `answer_priority` (`level`, `wait` or `others`), `list_priority_releases` (with `search: again | wider`) and `grab_priority_release` (with `confirm`). Refusals carry a code: `not_found`, `not_eligible`, `limit`, `no_question`, `level_gone`, `budget`, `needs_confirm`, `refused`, `unknown_release`. Events `priority.started`, `priority.switched`, `priority.asked`, `priority.listed`, `priority.noted` and `priority.ended` are kept in History and name who acted.
- Licence: the code is published under the PolyForm Strict License 1.0.0 (copyright jrand0m, all rights reserved). Copying the code, in whole or in part, and clean-room re-implementations of the product are forbidden. Releases up to and including v0.14.2 remain under AGPL-3.0-or-later. Every source file carries the copyright and licence notice, `just lint headers` (part of `just lint all` and CI) checks new files for it, and the licence is declared as `PolyForm-Strict-1.0.0` in the container image labels, the deb/rpm/apk, AUR, Homebrew, Scoop and winget metadata, the Helm chart, the Ansible role, the bundled plugin manifests and the project site.

## v0.14.2

### What's new

- lootarr has an icon: two ships lashed deck to deck, gold crossing the rails. It shows in your browser tab, in the sidebar and on your home screen when you add lootarr there.
- The project page opens with a new pixel-art banner and badges for the build, the latest release and how releases are verified.

### Details

- The web UI ships a favicon (a 16 × 16 px drawing, as SVG and as ICO with 16, 32 and 48 px), app icons at 192 and 512 px, an Apple touch icon and a web manifest (`manifest.json`), so browsers and phones can install it with its own icon and colour. The sidebar shows the same 16 px mark; the documentation site uses it too.
- README: a pixel-art banner and two rows of badges (CI, security checks, latest release, licence, Go version, container image, website; reproducible builds, cosign signatures, SLSA provenance and SBOM, each linking to VERIFYING.md).
- The plugin conformance test no longer fails on slow shared machines; the module start budget keeps its own test.

## v0.14.1

### What's new

- Imports that hit a problem on your side now wait safely in the queue until you fix it, and an item that keeps failing is paused with a note on Health.
- Upgrading a large movie is instant: replaced files are set aside right next to your library, and upgrades go through even when that step needs your attention.
- Episodes land on the right number even when release groups count seasons differently, and titles with accents find their plain spellings.
- lootarr answers right away while it updates a large database, and Health points out qBittorrent settings that could lose downloads.
- Indexers with unusual feeds keep delivering, private trackers stay private, and interactive search counts failed, waiting and skipped indexers exactly.

### Details

- **Local problems block an import instead of failing it.** A file that cannot be placed or recorded is no longer reported as failed with `path-not-found`, which blocklisted a good release and grabbed another one. The import is blocked with a reason code that names the cause: `no-space` (the file system is full or a copy would break the reserve), `permission` (permission denied or a read-only file system, on the payload or the library), `path-not-found` (the payload is gone), `conflict`, `recycle-failed` (the file at the destination could not be recycled first), `record-failed` (the library record could not be written) or `place-failed` (anything else). The download stays complete in its client, nothing is blocklisted or searched again, and Retry import imports it once the cause is fixed. No space and no write access also refresh the root folder's health at once. Only a release at fault (an unsafe payload) still fails an import.
- **Recycling never fails an upgrade.** The replaced file is recycled after the new one is in place; when that does not work (the `upgradereplace` rule is in dry-run or off, the recycle area is full, no permission) the upgrade still counts, the old file stays where it was and Health shows a "Recycle area" entry starting with "recycle failed:" until a recycle works again. When the new file takes the old file's name, the old one must be recycled first; if it cannot be, the import is blocked with `recycle-failed` and nothing is lost.
- **Recycle area on the library's file system.** Replaced and deleted files now go to a hidden `.lootarr-recycle` folder in their root folder, a rename that copies nothing. The data folder's `recycle` area is used only for files outside every root folder or when the rename fails, and then only after checking that the copy fits. Files recycled there by earlier versions stay until the purge rule removes them; the purge, the 7-day retention and undo work on both areas. Payload scans skip hidden folders, and the library check only looks at the files lootarr records.
- **Held items.** When one item's downloads fail, or are removed for an unsafe payload, 3 times within 24 hours, lootarr stops grabbing it on its own: the failed release is still blocklisted, but no new search or automatic grab follows (RSS, backlog and failure follow-ups alike). Health lists it as a "Held item" that needs action, with the last reason. Grabbing a release by hand from interactive search, or an import that works, starts the count again and clears the entry. Settings under `automation.repeatedFailures`: `limit` (0 never holds) and `window`.
- **Episode titles.** A single-episode release or file that names its episode (`Show.S09E10.Familyland.1080p…`) is matched by that title when its number points at an episode with another title, or at none: the one other episode of the series with that title is meant, since release groups and the metadata provider sometimes count seasons or episodes differently. When several other episodes carry the title, the release matches no episode, so nothing is grabbed or imported on a guess. Releases without a title, with a title no episode carries or with a placeholder title ("Episode 11", "TBA") keep their numbers, as do season packs and multi-episode releases. This applies to the RSS sync, searches and imports.
- **Startup.** The web server listens before the database is backed up and migrated. Until lootarr is ready, `GET /api/v1/health` answers 503 with `"status":"starting"` and the current phase (backing up the database, with a percentage; migrating the database; starting services), the new `GET /api/v1/health/live` answers 200, and every other request gets 503 with `Retry-After`. Once lootarr is ready, `/api/v1/health/live` keeps answering 200 while the process serves. `lootarr healthcheck` counts a starting server as alive; `lootarr healthcheck ready` succeeds only once it is ready. The Helm chart and the Kubernetes manifests point their startup and liveness probes at `/api/v1/health/live`; readiness stays on `/api/v1/health`.
- The pre-migration backup is logged when it starts (database size), every 30 seconds while it runs (bytes written) and when it ends (backup size and duration), followed by the migrations and how long they took. A backup is written under a `.partial` name and renamed once complete; a failed or cancelled backup is removed, and partial files left by an interrupted start are cleared at the next backup.
- **qBittorrent.** A finished torrent that qBittorrent checks again (`checkingUP`, for example with "recheck torrents on completion") counts as downloading until the check ends, so imports start on verified data only. The instance test (every 10 minutes) also reads qBittorrent's settings and shows a "Download client settings" warning in Health when qBittorrent removes torrents at a share limit (ratio, seeding time or inactive seeding time with the action "remove" or "remove with files") or saves lootarr's downloads inside a library root folder. A magnet link without trackers is refused with an explanation while DHT is off in qBittorrent, since it could never start.
- **Private trackers.** For private and semi-private definitions, lootarr no longer builds a magnet link from a release's info hash; it uses the site's own download link, so the torrent keeps its passkey announce and stays off public trackers and DHT. A row that offers only an info hash is left out. A magnet the site itself returns is still used. Public definitions are unchanged.
- **Feed dates.** Publish dates are read leniently for Torznab feeds and site definitions alike: RFC 822 dates with or without the weekday, seconds or zone, one-digit days, two-digit years, spelled-out names, offsets with a colon, the zones RFC 822 names (EST, PDT and the like; other abbreviations count as UTC) and a trailing comment, plus ISO 8601 forms and unix timestamps.
- A release without a readable date is offered on every RSS sync, where before it was dropped after the first; only dated releases move the sync position.
- **Torznab capabilities.** When an indexer answers its capabilities request with a broken document or says it does not support one, searches go on as text searches over the standard categories (movies 2000, audio 3000, TV 5000, books 7000) until a connection test reads good capabilities. The connection test still reports the problem. Credential, network and rate-limit errors are reported as before.
- **Jackett.** The Torznab address example in the help text, the configuration reference and the example config now names a single Jackett indexer. An address pointing at Jackett's combined `/indexers/all` endpoint is accepted with a warning, at config load (`lootarr config validate` and the startup log) and as a Settings row in the indexer's connection test: that endpoint's capabilities describe none of the indexers behind it and its results mix them. Plugin settings can carry such warnings in general.
- **Title matching.** Movie and series titles are compared without accents and diacritics ("Amélie" and "Amelie", "Søn" and "Son"), the folding music matching already used.
- **Search counts.** A search summary's `failed` counts only indexers that answered with an error. Indexers that timed out, were queued for a rate-limit slot past the search budget, or were skipped at their query limit are counted as `timedOut`, `queued` and `skipped` in the search answer and in the interactive stream's closing line. The interactive search strip, its empty-result note and the search notices all use these counts, for example "7 indexers: 1 failed, 4 queued".
- **Wait times.** A queued indexer in interactive search, the rate-limit note in Health and in Settings › Indexers, and the Telegram health message show the day of a wait that ends on another day: "tomorrow 15:06", "3 Dec 09:30", or with the year when it differs.

## v0.14.0

### What's new

- Clicking the eye on a few seasons now gathers them into one combined search a moment later.
- A long-running series wanted in several seasons is searched once as a whole where your indexers allow it.
- Search results are kept for a day, so searching again is instant and your indexers are asked far less often.
- Kept results show their age in interactive search, with fresh seeder counts for public torrents and a button to search the indexers again.
- Each episode downloads from one source: a download in the queue, a whole-series pack included, covers its episodes until it is done, and a pack that arrives later takes over the single episodes that have not started. Episodes a pack is fetching show as queued in that pack, with its progress.

### Details

- **Nice indexing.** Each indexer is asked a question once and its answer is reused. Turning monitoring on for seasons, episodes, a series, albums or an artist now starts a search, and clicks on one series or artist gather into one bundle that runs 30 seconds after the last click (at most 2 minutes after the first). When the wanted episodes span several seasons, the series is searched once as a whole on indexers that can say whether their answer is complete (Torznab, and definitions that declare their page size, Knaben and The Pirate Bay among them); a complete answer then serves every season and episode search of the bundle, which otherwise run exactly as before, so the same releases are grabbed. When a season search grabs nothing, its per-episode follow-ups are answered from the season's complete answer. History records each bundle with the searches sent and those answered from stored results.
- Every indexer answer is kept for 24 hours (in the database, download links sealed) and answers the same search again, from a bundle, the backlog, a search button or interactive search; new uploads still arrive through the RSS sync. The search after a failed download always asks the indexers anew. Seeder counts of kept answers older than an hour are refreshed from the trackers of public torrents before they are used; private torrents are never scraped. An answer from kept results needs no query-limit slot. Interactive search says, per indexer, how old a kept answer is and offers "Search the indexers again" (`?fresh=1` on the release endpoints).
- Settings under `automation.niceIndexing`: `enabled`, `quietFor`, `waitAtMost`, `keepResults`, `maxResults`, `seriesResults`, `refreshSwarmAfter`. Definitions may declare `search.pageSize`.
- **One download per episode.** An episode counts as in the queue while any download that covers it is live (a single, a season or a multi-season pack, stalled ones included). Searches leave it out: the hourly backlog skips it before picking the due episodes (so it takes no slot of the 30), and episode, season and series searches, "Search now" included, do not search it; RSS and search results for it are declined as "Already in the queue", whatever their quality. An upgrade waits until the download is imported. Interactive search still lists the releases, and grabbing one by hand still works. Once the download fails, is removed or is imported, the episode is searched as before. Movies and music are unchanged.
- When a grab covers several episodes, live downloads whose episodes it all covers and that have not received a byte yet are removed from the download client with their files, recorded in History as superseded by the pack, without blocklisting and without a new search. Downloads already under way, finished or held keep going.
- Season packs named with a list, such as `S12/S13`, `S12&S13` or `Season 12/13`, now cover both seasons.
- The search answer (`POST …/search`) carries `inQueue`, the number of episodes left out because they are in the queue; the search notices say so. Wanted › Missing › TV has a Status column.
- The plugin catalogue, its signature and plugin module downloads follow redirects, so a catalogue address on a release download page (the default one included) reaches the file host it hands off to. Up to 5 redirects are followed, only to http and https addresses, and a catalogue that starts on https never continues over plain http. Each redirect target passes the same outbound allow list and address checks as the first address. A redirect loop or too many redirects is reported as such in Settings. The cached catalogue is still checked for changes after a redirect, with the host that served it, and the signature is verified as before.

## v0.13.0

### What's new

- Sort the download queue by status: one click on the State column lines up your downloads from A to Z, from Z to A, or grouped by what they are doing right now.
- The grouped view puts active downloads on top, then the ones waiting their turn, then anything that needs a look.
- The queue still opens in its familiar order, ready to go.

### Details

- The Queue table sorts by State: click the State header to order the downloads by state from A to Z, then from Z to A, then grouped by what they are doing (downloading, then queued, then errors, then everything else, paused and held included); a fourth click starts over. Downloads with the same state keep their place in the client queue, and the header shows which order is on ("State · grouped" for the grouped one). The Queue still opens sorted by queue position.

## v0.12.0

### What's new

- Clear a jammed queue in one click: the new Downplay stalled button sends slow and stuck downloads to the back of the line and hands their slots to the next ones waiting.
- Fresh downloads get ten minutes to warm up first, and a short notice tells you exactly what moved.
- The queue now shows each download's place in line, with a badge on the ones that stepped back.
- Works hand in hand with queue rotation and your assistant, and every run is recorded in History.

### Details

- **Downplay the stalled.** A new button on the Queue screen sends every download that holds one of the download client's active slots but gets less than 500 KiB/s (stalled torrents and magnets stuck fetching metadata included) to the bottom of the client queue, and moves as many downloads next in line to the top so they take the freed slots. Downloads that started in the last 10 minutes keep their chance, and torrents lootarr did not grab, held, paused and erroring ones and other kinds' shadow mode are never moved. A notice says how many moved and which clients were skipped. With queue rotation on, rotation keeps the result: the downplayed downloads wait their turn (1, 2, 4… hours, as after a slow trial) and the promoted ones count as running downloads. Also `POST /api/v1/queue/downplay` (`dryRun`, `thresholdKiB`) and the MCP tool `downplay_stalled`; History records each run.
- The Queue shows each download's place in its client queue and is sorted by it; downloads sent down by the button carry a "Downplayed" badge until they run again or you move them (`GET /api/v1/queue/order`).

## v0.11.1

### What's new

- Smoother queue rotation: downloads that run well keep their slot, and slow ones make room sooner.
- Tidier logs: each round of tracker checks reports in one clear summary line.

### Details

- Queue rotation no longer parks a well-running torrent and resumes it in the same minute when extra trials fill free slots. That churn also kept resetting the torrent's 15-minute check, so a slow torrent in a main slot could stay there.
- Each tracker scrape logs one summary line: how many torrents were asked, over how many trackers, and how many got an answer.

## v0.11.0

### What's new

- Queue rotation keeps your download slots busy with downloads that are really moving, while waiting ones get a fair trial.
- Waiting downloads are ranked by how many people share them, so the most promising start first.
- Optional cleanup for releases that stay dead for days: lootarr hands them to a partner instance or finds a fresh copy.

### Details

- **Queue rotation.** lootarr can order your torrent client's queue so its download slots go to torrents that actually download. Most of the slots (the band, normally your client's active-download limit) run torrents proven fast; a share of them keeps trying waiting torrents, the most promising first, for a 10-minute trial (20 minutes for a magnet still fetching its metadata). A torrent below 2 KiB/s in its trial, or a running one that stays below it for 15 minutes, goes to the bottom of the queue and waits 1, 2, 4, 8, 16, then 24 hours before its next trial; a bigger swarm since its last trial ends the wait early. When every waiting torrent is in its wait, all slots run proven torrents until something new arrives. Turn it on with `automation.rotation.mode: live` (or `dry-run` to only log the moves); `band` and `probeShare` size it. Held, paused and erroring torrents, other kinds' shadow mode and torrents lootarr did not grab are never moved.
- lootarr asks the trackers of public torrents how many seeders their swarms have (every 30 minutes, standard UDP and HTTP scrape), so queued torrents rank by real swarm size. Tracker addresses are kept in memory only; private torrents are never scraped.
- A new rule, `deadrelease` (dry-run by default), gives up a torrent that failed four trials, has not progressed for two days and whose trackers report no seeder: it is first offered to a federation peer, otherwise removed with its files, its release blocklisted and the item searched again. Set `automation.rules.deadrelease.mode: live` to let it act.

## v0.10.0

### What's new

- Federation: connect several lootarr instances and share wanted lists, choosing per partner which kinds of media to share.
- Changes reach every instance within seconds, and an instance that was offline catches up as soon as it returns.
- Instances tell each other which release worked, so the others pick the right one the first time.
- A partner can supply the files directly when a download stalls or no indexer has them.
- New status views show partners, sync progress and transfers.

### Details

- **Federation.** Several lootarr instances can share their wanted lists, each for the kinds you choose per peer (for example movies with one instance, music with two). Adding, editing or removing an item on one instance reaches the others within seconds; an instance that was offline catches up when it returns, and any instance relays changes for the others. Each instance keeps its own root folders, indexers, quality profiles and media server. Set it up under `federation:` in the config (one token per pair of instances, https between them); `docs/federation.md` walks through it, and System › Federation shows peers, lag, recent changes and transfers.
- One switch, `federation.mode`, chooses how removals travel: `observed-remove` (the default; a removal reaches the peers, and an add made at the same time wins) or `grow-only` (items are only ever added). A removal that arrives from a peer stops monitoring the item and never deletes files. Instances in different modes pause their link and say so in Health.
- When an instance imports something, it tells its peers which release worked. A peer with the same indexer grabs that release from its own copy of it, a public tracker's release can be fetched by its magnet link, and otherwise the peer searches as usual. Passkeys, API keys and torrent files never leave the instance.
- A peer can be the download source: a torrent that stalls is fetched from a peer that has the files (checked against their checksums, resumable, within an optional bandwidth limit and time window), and an item that no indexer finds shows "Get from <peer>" when a peer has it.
- History names the instance a change came from, Health has an entry per peer, and the MCP server has a read-only `get_federation_status` tool.

## v0.9.0

### What's new

- lootarr notices when library files disappear from disk and puts the missing items back on the wanted list.
- Built-in safeguards keep your library intact when a disk is unplugged or unmounted.
- The hourly catch-up search now covers TV episodes and music albums as well as movies.

### Details

- lootarr notices library files that are gone from disk. Every hour (job `library.verify`, also runnable from System › Tasks or `POST /api/v1/jobs/library.verify/run`), and for one item when an assistant calls `rescan_item`, each tracked file is checked; a file the disk reports as not existing loses its record, its movie, episodes or tracks no longer count as having a file, History records it (`file.deleted`, reason `missing`), and monitored items are wanted again so the backlog searches them. Unmonitored items only lose the file.
- A root folder that is missing, not a directory, unreadable or empty while files are tracked in it (an unmounted disk usually leaves an empty folder behind) is never read as "everything was deleted": nothing in it changes and Health › Library files says why it was not checked. Files that cannot be checked for any other reason (permission, I/O errors) are left alone too. When more than half of a folder's files (at least 10) vanish at once they are still released, and Health shows how many.
- The hourly backlog search now covers TV episodes (several due episodes of one season are searched as the season) and music albums, each with its own budget of 30 searches per run, like movies.

## v0.8.4

### What's new

- Lists keep titles in view on narrower windows.
- Series show accurate episode counts.

### Details

- Lists keep the title readable on narrower windows: optional columns such as the next airing date and size are left out first.
- A series' episode total now includes every episode on disk, so a show with unmonitored episodes no longer reads "226 of 0".

## v0.8.3

### What's new

- Repeated searches treat slow indexers more fairly, so every search keeps its place in line.

### Details

- A search that skips an indexer because its next request slot opens after the search deadline no longer takes that slot, so repeated searches stop pushing a slow indexer further away.

## v0.8.2 — 2026-11-30

### What's new

- A new admin command resets learned rate limits for a quick fresh start after upgrading.

### Details

- `lootarr admin reset-limits [key…]` forgets learned rate limits (all, or the named services); restart lootarr afterwards. Use it after v0.8.1 to clear paces that v0.8.0 slowed down by mistake.

## v0.8.1 — 2026-11-30

### What's new

- Searches always finish promptly: indexers are searched in parallel, with a clear "Queued until" time when one needs a pause.
- Friendlier status for integrations that are pacing themselves.
- Title searches understand years, as in "Dune (2021)".
- Polish across profiles and add dialogs.

### Details

- Searches always finish: indexers are searched in parallel (20 s each, 45 s in all), a rate-limit wait that would outlast the search shows as "Queued until HH:MM" instead of hanging, and lootarr's own pacing is no longer mistaken for the indexer throttling it.
- A rate-limited integration shows as "Waiting until HH:MM" without a URL/DNS hint and no longer counts as needing attention.
- Title searches read a trailing year (`Night of the Living Dead 1968`, `Dune (2021)`).
- Profile names stay current everywhere after migrations and profile changes.
- Add dialogs say which setting adds a missing metadata source; the migration plan summary counts lootarr's own entries.

## v0.8.0 — 2026-11-30

### What's new

- Telegram bot: search, add and remove movies, series and music from your phone, check downloads and health, and get alerts, all limited to the accounts you pair.
- Built for spotty connections: every command runs once and replies arrive as soon as the connection is back.
- Smoother moves from Radarr and Sonarr, with migration sources you set once in the config.
- See every torrent in your download clients at a glance.

### Details

- Migration: a Radarr or Sonarr profile that lists two qualities sharing one lootarr rung (DVD and DVD-R) comes across with them merged, instead of being refused as "DVD is listed twice"; the plan notes the merge.
- Telegram bot, an optional plugin module: search movies, series and music and add them with a profile choice, remove items with an expiring confirmation (keep or delete files), see a brief download status with a refresh button, and check health, from your phone. Only paired accounts may use it: lootarr shows a one-time code (Settings › Plugins & integrations › Telegram › Pair a phone, or in the log on first start) that you send as `/pair CODE`; codes expire after 10 minutes and survive restarts. Optional alerts for grabbed, imported, failed downloads and integrations that stop working.
- The bot is built for flaky connections: long polling with backoff and jitter (capped at one minute), a saved update position so no command runs twice after a drop or restart, a saved outbox for replies, status messages edited in place, and clear "queued" or "unavailable" answers when indexers, metadata or download clients cannot be reached. Its health shows under integrations.
- New plugin kind `chatbot`: lootarr runs the network loop and the module answers one bounded call at a time; module secrets are masked in logs and health, and request URLs are left out of errors.
- `/status` and the new read-only assistant tool `list_client_torrents` list every torrent in the download clients, not only lootarr's queue, with a summary of downloading, seeding and stalled items and speeds.
- Module files in the plugins folder are installed before the config is read, so a config entry for a module validates on the very first start.
- Modules receive integer list settings as numbers.
- Migration sources can be named in the config: `migration.sources.<name>` with `type` (sonarr, radarr, lidarr or prowlarr), `url` and `apiKey`, usually as a reference such as `${env:SONARR_API_KEY}` (env form `LOOTARR_MIGRATION_SOURCES_<NAME>_TYPE|URL|APIKEY`). System › Migration lists them first with the address and "Set from config", checks them on the server with the configured key, and sends only their names; sources typed by hand still work beside them. `lootarr migrate plan|run --source=<name>` uses them from the command line. The key never appears in answers, reports, logs, exports or health.

## v0.7.0 — 2026-11-29

### What's new

- A new name: corsarr is now lootarr, with a step-by-step guide to carry an existing install across.
- Direct-play profiles: pick the devices you watch on and lootarr grabs files that play smoothly on all of them.
- Plugins can provide ready-made quality profiles that stay up to date for you.
- A new project website with quick setup for Docker, Podman, Linux, Windows, macOS and NAS.

### Details

- The project is renamed from corsarr to lootarr, everywhere and without aliases: binary and command `lootarr`, image `ghcr.io/jrand0m/lootarr`, Helm chart `oci://ghcr.io/jrand0m/charts/lootarr`, deb/rpm/apk packages `lootarr`, archives `lootarr-<os>-<arch>`, repository `github.com/jrand0m/lootarr` (the old URL redirects), Go module `github.com/jrand0m/lootarr`. Releases up to v0.6.0 and the `ghcr.io/jrand0m/corsarr` image stay published under the old name.
- Nothing reads the old names: a lootarr started on an existing install sees an empty data dir and leaves the old files untouched. To carry an install over:
  1. Stop corsarr.
  2. Switch to the new image, package, chart or archive (on packages, install `lootarr` and remove `corsarr`; the service user is now `lootarr`).
  3. Move the data dir to its new place if it carries the name (for example `/var/lib/corsarr` → `/var/lib/lootarr`), and keep `secret.key` with the database: it unlocks stored secrets and the API key.
  4. In the data dir rename `corsarr.db` to `lootarr.db`, together with `corsarr.db-wal` and `corsarr.db-shm` if they exist; rename `backups/corsarr-*.db` to `backups/lootarr-*.db`; delete `corsarr.lock`.
  5. Rename environment variables from `CORSARR_…` to `LOOTARR_…`, including `CORSARR_CONFIGFILE` and the `${env:CORSARR_SECRET_…}` references inside config files; `lootarr config validate` names any reference left unset.
  6. Move the config file to `lootarr.yml` (or `lootarr.yaml`) in `/etc/lootarr/`, `$XDG_CONFIG_HOME/lootarr/`, `~/.config/lootarr/` or the working folder, or pass `--configFile=`.
  7. Start lootarr and sign in once: the session cookie is now `lootarr_session`.
  8. Reinstall plugin modules from the catalogue: modules built for the old interface do not load. The bundled modules are rebuilt as Transmission 1.1.0, rTorrent 1.1.0 and Direct-play profiles 1.1.0.
  9. On Windows the service is now `lootarr` with its log in `lootarr.log`: uninstall the old service and run `lootarr service install`.
- Plugin authors: the module interface is renamed (host module `lootarr_v1`; exports `lootarr_abi_v1`, `lootarr_alloc`, `lootarr_free`, `lootarr_call`; manifest section `lootarr.manifest`), the plugin index is signed over `lootarr-plugin-index-v1` and its entries carry `minLootarr`; rebuild against `github.com/jrand0m/lootarr/sdk/go`. Signatures and semantics are unchanged.
- Direct-play profiles, an optional plugin module: pick the devices you watch on (Apple TV, Fire TV, Chromecast/Google TV, Roku, Shield, consoles, TVs, phones, browsers) and a size per profile (Low, Medium, High, Ultra); it creates custom formats and profiles that only grab files every chosen device plays directly, keeps them updated, and hands them over to you when detached or uninstalled. Offered on first run under Settings › Profiles › Set up quality.
- Profile providers: a new plugin kind that declares custom formats and profiles; the profile editors show them as managed, with detach, re-attach and adoption of matching existing items.
- Settings forms gain grouped multi-choice fields; forms with nothing to save no longer show a save bar.
- Project website with quick setup for Docker, Podman, Linux, Windows, macOS and NAS.
- MCP resources are `lootarr://…`, the HTTP user agent is `lootarr/<version>` and the legacy API reports the app name `lootarr`.

## v0.6.0 — 2026-11-28

- Custom formats: conditions on release title, group, edition, source, resolution, quality modifier, video codec, audio codec and channels, HDR, Dolby Vision fallback, container, video bit depth, language, indexer flags, size, release type and year, each with negate and required; profiles score them, reject on a match or set a minimum score.
- Custom quality profiles: allowed qualities and groups, cutoff, upgrade-until score and step, and size limits per quality; one profile can serve TV and movies. Edit both under Settings › Profiles and Settings › Custom formats (built-in profiles duplicate into editable copies), or as config-as-code under `customFormats` and `qualityProfiles`.
- Migration carries Sonarr and Radarr custom formats and profiles over exactly: identical ones from both apps become one, items keep their profile, and anything that cannot be carried over is listed per condition.
- Indexers: halfleech, partial freeleech and double upload flags are read from Torznab feeds.
- Naming settings per kind (`naming.tv|movie|music`): rename on or off, colon replacement, folder and file templates; unset values keep today's names.
- Migration: the sources' naming comes across as a `naming` snippet with a per-token report (exact, approximate, or no equivalent).
- Migration: indexers served through an indexer manager share one API key variable, reusing the reference your config already has for that manager.
- Migration: a kind whose mode the config file already sets as wanted is reported with nothing to change.
- Migration: Bluray-576p and AAC-VBR files keep their quality (new ladder rungs); downloadImported and albumImportIncomplete history rows are imported.
- Migration report: real start and finish times and how long each source took to read.
- Plugin catalogue: install, update, roll back and uninstall plugin modules from the signed index your release publishes, without a restart; downloads are checked against the index's SHA-256 and the index against its signature.
- `plugins.uiInstall: false` locks module changes in the web UI and the API (the Kubernetes, Helm and systemd samples ship locked); `plugins.install` installs modules from the catalogue at start; `plugins.autoUpdate` takes patch or minor updates that ask for no new permissions.
- Module installs, updates, rollbacks and uninstalls are recorded in History with version and hash; the assistant tool `list_plugins` lists plugins and modules read-only.
- Uninstalling a module keeps its instances in the config; they report the module as not installed and run again after a reinstall.
- Settings › Plugins & integrations › Installed modules: each module's status, version, kind, what it may reach and the instances using it, with rollback and uninstall.
- Module pages show the module's details, permissions and the instances using it with their settings and action buttons (for example Test connection); a new-instance form is checked by the server and turns into ready-to-paste YAML, secrets as environment references.
- Settings › Catalogue: install or update modules from the signed catalogue after reviewing their permissions; updates that ask for more wait for approval; a stale or unreachable catalogue says so. `plugins.uiInstall: false` locks these changes and the pages show where the lock is set.
- Transmission (3.x, 4.x) and rTorrent (0.9.8, 0.10, XML-RPC over HTTP) download clients as installable plugin modules, with every optional capability; see `plugins/transmission` and `plugins/rtorrent`.
- `just build plugins [id|all]` builds plugin modules reproducibly; the SDK gains a request adapter for protocol clients.
- Releases include the plugin modules (`<id>-<version>.wasm`) and `plugins-index.json` with its Ed25519 signature; modules are rebuilt on both release runners and compared, listed in `SHA256SUMS`, and attested with provenance and an SBOM.
- Release builds include the plugin SDK sources the binary needs.
- Fix: empty names, quality labels and condition values fall back to readable labels instead of blanks; env import no longer fails when a list or map key follows a plain value.
- Fix: `corsarr plugin test --start-budget` for slow machines.

## v0.5.6 — 2026-11-28

- v0.5.5 was tagged but never published (its build failed); everything below ships here.
- Fix: `mcp stdio` relay could read the session id while it changed.
- Movies now show their posters: the movie list, poster grid, detail page and add dialog use the movie's artwork (posters of movies already in the library are filled in from stored metadata on upgrade).
- Artwork is served by corsarr from its own cache (`/api/v1/images/…`): fetched once through the shared client, shrunk and re-encoded, still shown when the provider is offline; the browser no longer contacts the metadata provider. Albums and artists get Cover Art Archive covers.
- New `cache` settings: on/off, folder, size cap, stored quality and widths, and how artwork shrinks near the cap (lower quality, then smaller, then the least recently viewed is removed, library artwork last).
- System › Health shows the artwork cache's use against its cap, hit rate and last shrink, with a Clear cache action.
- Movies and series keep the provider's backdrop as fanart.
- Migration plan: copy the shown rows as text or JSON, or download them.
- Migration plan: the config-file snippet folds away as optional, and the environment variables for API keys are listed one per line with a copy button.
- Interactive search leads with the decision: each result says what automatic search would do (the single pick, accepted but outranked and why, or rejected with the main reason in one line); the full reason list folds under "Why it was rejected?", and the separate override notice is gone.
- Interactive search shows seeders against leechers with a ratio bar and health word, whether the whole payload is available (with file count, times downloaded and the tracker's seed ratio when the indexer reports them), and how close each release is to the profile, above or below target.
- Interactive search can sort by automation order, closest to profile, seeders, size, newest or quality; the choice stays in the page link.
- Indexers: a missing seeders/peers count is no longer read as zero; Torznab `files` and `minimumratio` are carried through.
- Plugin modules: add download clients as sandboxed WebAssembly files without a new corsarr build; drop them into the plugins folder or use `corsarr plugin load`, hot-swapped on upgrade with rollback to the previous version. See `docs/plugins.md`.
- `corsarr plugin list|test|load|unload|rollback`; `plugin test` verifies a module and runs the download-client conformance suite against it.
- Go SDK for modules (`sdk/go`) with a test harness and an example download client.
- New `plugins` settings: plugins folder, built-ins to switch off, and memory, time, concurrency and size limits for modules.
- Plugin settings forms are typed data checked on the server: a closed set of field types, plain text with a small emoji set, per-field errors.

## v0.5.4 — 2026-11-28

- Rate limits are learned per service (announced limits first, then where it throttles) and requests are kept below them; observed limits are re-checked gently about once a week while there is demand. See them in System › Health; settings under `server.rateLearning`.
- Media-type mode badges explain Disabled, Shadow and Active on hover.
- Config-managed fields show only a lock; hover names the key and where it is set.
- Add movie, series and artist forms line up on a two-column grid.
- Groundwork for Transmission and rTorrent download clients (protocol clients; installable modules come later).

## v0.5.3 — 2026-11-27

- Migration wizard: sources and path rewrites are checked as you type, each field has a Test button, and config-managed parts are flagged before the run.
- Config-managed values show as the value with a lock; hover names the key and where it is set (file, arguments or environment).
- Manual grabs can pick the download client.
- Assistants (MCP): add a download by URL, see why something wasn't downloaded (top rejection reasons), output schemas for every tool, three prompts (weekly digest, something to watch, why not downloaded), resource notifications through `mcp stdio`.
- Settings › General: read-only assistant key and assistant settings.

## v0.5.2 — 2026-11-27

- Fix: newer qBittorrent (5.2+) logins were read as errors.
- Fix: a second torrent could be skipped as "already added" when the client returned other torrents.

## v0.5.1 — 2026-11-26

- Native Windows service: `corsarr service install|start|stop|status|uninstall`.
- Download clients: priority levels (low, normal, high, force), ratio and upload speed in the queue, retry of a failed import, SABnzbd creates missing categories.
- Deploy samples: Proxmox LXC, NixOS flake, Ansible role, Portainer/CasaOS/Umbrel templates.
- CI actions pinned by commit; Helm chart attestation fixed.

## v0.5.0 — 2026-11-26

- Assistants (MCP): `/mcp` endpoint and `corsarr mcp stdio`; request movies, shows, music (down to a single track) and control download clients. Off by default.
- Download-client control: pause/resume all, speed limits, recheck, reannounce, category, per-download state history; shadow mode records instead of sending.
- New SABnzbd-compatible download client.
- `corsarr config defaults` and a generated configuration reference (`docs/configuration.md`).
- Runs unprivileged: refuses root without `--allow-root`, clear errors for unwritable folders, `data.umask`, optional outbound host allow list.
- Reproducible releases: rebuilt and compared on two architectures, signed image, SBOM and provenance for every file, deb/rpm/apk packages, Helm chart; `corsarr version --json` and an About screen.
- Deploy samples: docker, compose, Helm, Kubernetes, systemd, Podman, packages, Homebrew, Scoop, winget, launchd, Unraid, NAS, Nomad, Swarm, AUR.

## v0.4.0 — 2026-11-26

- Migration from Lidarr (artists, albums, track files, profiles, queue, history).
- Sonarr/Radarr/Lidarr/Prowlarr-compatible API under `/legacy/<app>` for Jellyseerr and Homepage widgets.

## v0.3.1 — 2026-11-25

- `corsarr admin reset-password` sets a forgotten admin password from stdin.

## v0.3.0 — 2026-11-25

- Music: better search queries, edition matching by payload, track matching by tags, pure-Go tag reading.
- Indexers: tolerant Torznab parsing, anti-bot pages reported as blocked, per-site encodings, form logins.
- Imports: path mapping for download clients, junk files skipped, torrents without a root folder handled.

## v0.2.0 — 2026-11-24

- Music library (artists, albums, editions) with MusicBrainz metadata and TrubadurCamp / MechanicalWavesCloud sources.
- Migration from Sonarr, Radarr and Prowlarr (`corsarr migrate` and System › Migration).
- Indexers managed in the UI, tracker definitions, Torznab feeds.

## v0.1.0 — 2026-11-23

- First public source: movies and TV, indexers, qBittorrent, imports, web UI.
