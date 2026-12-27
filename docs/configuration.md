# Configuration reference

<!-- Generated from the built-in schema by `just docs config`; edit the schema, not this file. -->

lootarr reads its settings from exactly one source each time it starts, picked in this order:

1. **A YAML file**: the one named by `--configFile=…` or `LOOTARR_CONFIGFILE`, otherwise the first
   `lootarr.yml` (or `lootarr.yaml`) found in `/etc/lootarr/`, `$XDG_CONFIG_HOME/lootarr/`,
   `~/.config/lootarr/` and the working folder. The file is watched: settings marked live apply
   without a restart.
2. **Command-line arguments**, such as `--server.address=:8090`.
3. **Environment variables** starting with `LOOTARR_`, such as `LOOTARR_SERVER_ADDRESS=:8090`.
4. **The built-in defaults** listed below.

Sources are never mixed: when a file is used, arguments and variables are ignored (lootarr warns
about them). Anything you leave out keeps its default. The key `server.address` is written
`server: { address: … }` in the file, `--server.address=…` as an argument and
`LOOTARR_SERVER_ADDRESS=…` as a variable. Keys match in any letter case.

Secrets are best given as a reference: `${env:NAME}` reads an environment variable and
`${file:/run/secrets/name}` reads a file. Their values are never printed.

In keys, `<name>` is a name you choose (lower-case letters and digits, starting with a letter)
and `<n>` is a list position starting at 0. **Live** says whether a change in the watched file
applies at once (yes) or needs a restart (no).

The same reference is printed by `lootarr config defaults` (add `--format=markdown`, `yaml`
or `env`). A commented file with every default is in
[`deploy/lootarr.example.yml`](../deploy/lootarr.example.yml).

The `federation.*` settings are explained as a whole in [federation.md](federation.md).

## Settings

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `version` | `1` | `LOOTARR_VERSION` | `--version=` | no | Format version of the configuration; leave it at 1. |
| `server.address` | `:8090` | `LOOTARR_SERVER_ADDRESS` | `--server.address=` | no | Address and port the web UI and API listen on; change the port when 8090 is taken, or add a host to listen on one network interface only. |
| `server.basePath` | — | `LOOTARR_SERVER_BASEPATH` | `--server.basePath=` | no | Path prefix when a reverse proxy serves lootarr under a sub-path, for example /lootarr; leave empty when it has its own host name. |
| `server.publicUrl` | — | `LOOTARR_SERVER_PUBLICURL` | `--server.publicUrl=` | no | Address people open lootarr at, sub-path included, for example https://lootarr.example.invalid; chat messages link to the web UI with it. Leave empty to send no links. |
| `server.egressAllow.<n>` | — | `LOOTARR_SERVER_EGRESSALLOW_<N>` | `--server.egressAllow.<n>=` | no | Hosts lootarr may contact (exact name, *.domain or an IP range); leave empty to allow every host, or list hosts to lock outgoing traffic down. |
| `server.rateLearning.enabled` | `true` | `LOOTARR_SERVER_RATELEARNING_ENABLED` | `--server.rateLearning.enabled=` | no | Learn where each service starts throttling and keep requests below it; turn off to use only the configured limits. true or false. |
| `server.rateLearning.headroom` | `0.85` | `LOOTARR_SERVER_RATELEARNING_HEADROOM` | `--server.rateLearning.headroom=` | no | Share of a learned limit lootarr uses, between 0.1 and 1; lower it to stay further from the limit. |
| `server.rateLearning.probeEvery` | `168h0m0s` | `LOOTARR_SERVER_RATELEARNING_PROBEEVERY` | `--server.rateLearning.probeEvery=` | no | How often a limit found by throttling is gently re-checked while requests are waiting; 0 never re-checks. A duration such as 90s, 15m or 2h. |
| `data.dir` | `/data` | `LOOTARR_DATA_DIR` | `--data.dir=` | no | Folder for the database, the secret key, backups and logs; point it at storage that survives restarts and upgrades. |
| `data.umask` | `002` | `LOOTARR_DATA_UMASK` | `--data.umask=` | no | Permission mask for every file lootarr creates, in octal; 002 lets a shared media group write, 022 keeps files writable by lootarr only. |
| `data.backups.interval` | `168h0m0s` | `LOOTARR_DATA_BACKUPS_INTERVAL` | `--data.backups.interval=` | no | How often lootarr writes a backup archive of the database and the secret key to the backups folder; 0 turns scheduled backups off. A duration such as 90s, 15m or 2h. |
| `data.backups.keep` | `4` | `LOOTARR_DATA_BACKUPS_KEEP` | `--data.backups.keep=` | no | How many scheduled backups are kept; older scheduled ones are removed. Backups made by hand or before a restore or migration stay until you delete them. |
| `cache.enabled` | `true` | `LOOTARR_CACHE_ENABLED` | `--cache.enabled=` | no | Keep fetched artwork on disk; turn off to fetch artwork from the provider on every view. true or false. |
| `cache.dir` | — | `LOOTARR_CACHE_DIR` | `--cache.dir=` | no | Folder for cached artwork; leave empty to use the cache folder inside the data folder. |
| `cache.maxSize` | `1GiB` | `LOOTARR_CACHE_MAXSIZE` | `--cache.maxSize=` | no | Most disk space the cache may use, with a unit such as 500MiB or 2GiB. |
| `cache.images.quality` | `82` | `LOOTARR_CACHE_IMAGES_QUALITY` | `--cache.images.quality=` | no | JPEG quality of stored artwork, from 30 to 95; lower saves space, higher looks sharper. |
| `cache.images.maxWidth` | `600` | `LOOTARR_CACHE_IMAGES_MAXWIDTH` | `--cache.images.maxWidth=` | no | Widest a stored poster or cover may be, in pixels, from 100 to 2000. |
| `cache.images.backdropMaxWidth` | `1280` | `LOOTARR_CACHE_IMAGES_BACKDROPMAXWIDTH` | `--cache.images.backdropMaxWidth=` | no | Widest a stored backdrop may be, in pixels, from 100 to 4000. |
| `cache.images.degrade.qualityFloor` | `60` | `LOOTARR_CACHE_IMAGES_DEGRADE_QUALITYFLOOR` | `--cache.images.degrade.qualityFloor=` | no | Lowest JPEG quality artwork is reduced to before it is made smaller. |
| `cache.images.degrade.qualityStep` | `10` | `LOOTARR_CACHE_IMAGES_DEGRADE_QUALITYSTEP` | `--cache.images.degrade.qualityStep=` | no | How much the JPEG quality drops in each reduction step. |
| `cache.images.degrade.widthFloor` | `300` | `LOOTARR_CACHE_IMAGES_DEGRADE_WIDTHFLOOR` | `--cache.images.degrade.widthFloor=` | no | Narrowest a poster or cover is made, in pixels, before it is removed instead. |
| `cache.images.degrade.widthStep` | `0.75` | `LOOTARR_CACHE_IMAGES_DEGRADE_WIDTHSTEP` | `--cache.images.degrade.widthStep=` | no | Share of its width artwork keeps in each size reduction step, between 0.5 and 0.95. |
| `cache.images.degrade.highWater` | `0.9` | `LOOTARR_CACHE_IMAGES_DEGRADE_HIGHWATER` | `--cache.images.degrade.highWater=` | no | Share of the size cap at which shrinking starts, between 0.5 and 1. |
| `cache.images.degrade.lowWater` | `0.8` | `LOOTARR_CACHE_IMAGES_DEGRADE_LOWWATER` | `--cache.images.degrade.lowWater=` | no | Share of the size cap at which shrinking stops, between 0.3 and 0.95; keep it below highWater. |
| `log.level` | `info` | `LOOTARR_LOG_LEVEL` | `--log.level=` | no | How much is logged; use debug while tracking down a problem, warn or error to keep logs short. One of: debug, info, warn, error. |
| `log.recentLines` | `10000` | `LOOTARR_LOG_RECENTLINES` | `--log.recentLines=` | no | How many recent log lines lootarr keeps in memory for System › Logs; they also stay within 4 MiB, oldest first out. |
| `log.fileSize` | `10MiB` | `LOOTARR_LOG_FILESIZE` | `--log.fileSize=` | no | Size at which the log file in the logs folder of the data folder starts a new file, with a unit such as 10MiB. |
| `log.files` | `3` | `LOOTARR_LOG_FILES` | `--log.files=` | no | How many log files are kept, the current one included; 0 writes no log file (lines still go to the console and System › Logs). |
| `auth.mode` | `password` | `LOOTARR_AUTH_MODE` | `--auth.mode=` | no | How people sign in: password asks for the admin login or the API key, local lets devices on private networks in without one, proxy trusts the user name your reverse proxy sends. One of: password, local, proxy. |
| `plugins.dir` | — | `LOOTARR_PLUGINS_DIR` | `--plugins.dir=` | no | Folder for plugin modules; leave empty for the plugins folder inside data.dir. Drop a .wasm file here to install it. |
| `plugins.disabledBuiltins.<n>` | — | `LOOTARR_PLUGINS_DISABLEDBUILTINS_<N>` | `--plugins.disabledBuiltins.<n>=` | no | Built-in plugin ids to switch off, so a plugin module with the same id can replace them; leave empty to keep every built-in. |
| `plugins.memoryMiB` | `64` | `LOOTARR_PLUGINS_MEMORYMIB` | `--plugins.memoryMiB=` | no | Most memory one running module instance may use, in MiB; a module may ask for less, never more. |
| `plugins.callTimeout` | `10s` | `LOOTARR_PLUGINS_CALLTIMEOUT` | `--plugins.callTimeout=` | no | Longest one call into a module may run before it is stopped; a module may ask for less, never more. A duration such as 90s, 15m or 2h. |
| `plugins.concurrency` | `4` | `LOOTARR_PLUGINS_CONCURRENCY` | `--plugins.concurrency=` | no | Most calls one plugin instance runs at the same time; each runs in its own module instance. |
| `plugins.maxModuleMiB` | `32` | `LOOTARR_PLUGINS_MAXMODULEMIB` | `--plugins.maxModuleMiB=` | no | Largest module file accepted, in MiB. |
| `plugins.uiInstall` | `true` | `LOOTARR_PLUGINS_UIINSTALL` | `--plugins.uiInstall=` | no | Allow installing, updating, rolling back and removing plugin modules from the web UI and the API; set false to manage modules only through this config and the plugins folder. true or false. |
| `plugins.catalogue.url` | — | `LOOTARR_PLUGINS_CATALOGUE_URL` | `--plugins.catalogue.url=` | no | Address of the signed plugin index; leave empty for the official index of this release. With server.egressAllow set, allow this host and the host its downloads redirect to. |
| `plugins.install.<n>.id` | — | `LOOTARR_PLUGINS_INSTALL_<N>_ID` | `--plugins.install.<n>.id=` | no | Id of the plugin in the catalogue, for example transmission. |
| `plugins.install.<n>.version` | — | `LOOTARR_PLUGINS_INSTALL_<N>_VERSION` | `--plugins.install.<n>.version=` | no | Version to install, for example 1.2.0; leave empty for the version the catalogue offers. |
| `plugins.autoUpdate` | `off` | `LOOTARR_PLUGINS_AUTOUPDATE` | `--plugins.autoUpdate=` | no | Install newer catalogue versions of installed modules once a day: patch takes 1.2.x updates, minor takes 1.x updates, off never updates on its own. Versions that ask for new permissions always wait for you. One of: off, patch, minor. |
| `mediaKinds.tv.mode` | `active` | `LOOTARR_MEDIAKINDS_TV_MODE` | `--mediaKinds.tv.mode=` | yes | How lootarr handles TV series: disabled turns it off, shadow decides everything but only records what it would grab, active grabs and imports. One of: disabled, shadow, active. |
| `mediaKinds.tv.defaultProfile` | — | `LOOTARR_MEDIAKINDS_TV_DEFAULTPROFILE` | `--mediaKinds.tv.defaultProfile=` | yes | Key of the quality profile new TV series get when none is chosen; leave empty to use the setting from the web UI, else the built-in default. |
| `mediaKinds.movie.mode` | `active` | `LOOTARR_MEDIAKINDS_MOVIE_MODE` | `--mediaKinds.movie.mode=` | yes | How lootarr handles movies: disabled turns it off, shadow decides everything but only records what it would grab, active grabs and imports. One of: disabled, shadow, active. |
| `mediaKinds.movie.defaultProfile` | — | `LOOTARR_MEDIAKINDS_MOVIE_DEFAULTPROFILE` | `--mediaKinds.movie.defaultProfile=` | yes | Key of the quality profile new movies get when none is chosen; leave empty to use the setting from the web UI, else the built-in default. |
| `mediaKinds.music.mode` | `active` | `LOOTARR_MEDIAKINDS_MUSIC_MODE` | `--mediaKinds.music.mode=` | yes | How lootarr handles music: disabled turns it off, shadow decides everything but only records what it would grab, active grabs and imports. One of: disabled, shadow, active. |
| `mediaKinds.book.mode` | `disabled` | `LOOTARR_MEDIAKINDS_BOOK_MODE` | `--mediaKinds.book.mode=` | yes | How lootarr handles books: disabled turns it off, shadow decides everything but only records what it would grab, active grabs and imports. One of: disabled, shadow, active. |
| `rootFolders.<n>.path` | — | `LOOTARR_ROOTFOLDERS_<N>_PATH` | `--rootFolders.<n>.path=` | yes | Full path of a library folder as lootarr sees it, for example /media/movies. |
| `rootFolders.<n>.kind` | — | `LOOTARR_ROOTFOLDERS_<N>_KIND` | `--rootFolders.<n>.kind=` | yes | Which kind of media lives in this folder. One of: tv, movie, music, book. |
| `customFormats.<name>.name` | — | `LOOTARR_CUSTOMFORMATS_<NAME>_NAME` | `--customFormats.<name>.name=` | yes | Name shown in the web UI and in decision reasons. |
| `customFormats.<name>.conditions.<n>.kind` | — | `LOOTARR_CUSTOMFORMATS_<NAME>_CONDITIONS_<N>_KIND` | `--customFormats.<name>.conditions.<n>.kind=` | yes | What the condition looks at: title, group or edition (a pattern); source, resolution, modifier, codec, audio, channels, hdr, language, flag, releasetype, container, bitdepth or dvfallback (values); size in GB or year (min and max). One of: title, group, edition, source, resolution, modifier, codec, audio, channels, hdr, language, flag, size, releasetype, year, container, bitdepth, dvfallback. |
| `customFormats.<name>.conditions.<n>.pattern` | — | `LOOTARR_CUSTOMFORMATS_<NAME>_CONDITIONS_<N>_PATTERN` | `--customFormats.<name>.conditions.<n>.pattern=` | yes | Regular expression for title, group and edition conditions, matched without regard to case, for example \bDTS\b. |
| `customFormats.<name>.conditions.<n>.values.<n>` | — | `LOOTARR_CUSTOMFORMATS_<NAME>_CONDITIONS_<N>_VALUES_<N>` | `--customFormats.<name>.conditions.<n>.values.<n>=` | yes | One value, for example 2160 for a resolution or eac3 for an audio codec. |
| `customFormats.<name>.conditions.<n>.min` | — | `LOOTARR_CUSTOMFORMATS_<NAME>_CONDITIONS_<N>_MIN` | `--customFormats.<name>.conditions.<n>.min=` | yes | Lower bound of a size (GB, exclusive) or year (inclusive) condition. |
| `customFormats.<name>.conditions.<n>.max` | — | `LOOTARR_CUSTOMFORMATS_<NAME>_CONDITIONS_<N>_MAX` | `--customFormats.<name>.conditions.<n>.max=` | yes | Upper bound of a size (GB) or year condition; 0 means no upper bound. |
| `customFormats.<name>.conditions.<n>.negate` | `false` | `LOOTARR_CUSTOMFORMATS_<NAME>_CONDITIONS_<N>_NEGATE` | `--customFormats.<name>.conditions.<n>.negate=` | yes | Turn the condition around: it holds when the test fails. true or false. |
| `customFormats.<name>.conditions.<n>.required` | `false` | `LOOTARR_CUSTOMFORMATS_<NAME>_CONDITIONS_<N>_REQUIRED` | `--customFormats.<name>.conditions.<n>.required=` | yes | The format matches only when this condition holds; otherwise one condition of the same kind is enough. true or false. |
| `customFormats.<name>.conditions.<n>.except` | `false` | `LOOTARR_CUSTOMFORMATS_<NAME>_CONDITIONS_<N>_EXCEPT` | `--customFormats.<name>.conditions.<n>.except=` | yes | Language conditions only: hold when the release has a language other than the listed ones. true or false. |
| `qualityProfiles.<name>.name` | — | `LOOTARR_QUALITYPROFILES_<NAME>_NAME` | `--qualityProfiles.<name>.name=` | yes | Name shown in the web UI. |
| `qualityProfiles.<name>.kinds.<n>` | — | `LOOTARR_QUALITYPROFILES_<NAME>_KINDS_<N>` | `--qualityProfiles.<name>.kinds.<n>=` | yes | A media kind the profile serves. One of: tv, movie, music, book. |
| `qualityProfiles.<name>.groups.<n>.name` | — | `LOOTARR_QUALITYPROFILES_<NAME>_GROUPS_<N>_NAME` | `--qualityProfiles.<name>.groups.<n>.name=` | yes | Name of a group of several qualities, for example WEB 1080p. |
| `qualityProfiles.<name>.groups.<n>.qualities.<n>` | — | `LOOTARR_QUALITYPROFILES_<NAME>_GROUPS_<N>_QUALITIES_<N>` | `--qualityProfiles.<name>.groups.<n>.qualities.<n>=` | yes | A quality id from the ladder. One of: unknown, cam, telesync, telecine, screener, dvd, sdtv, webrip-480p, webdl-480p, bluray-480p, bluray-576p, hdtv-720p, webrip-720p, webdl-720p, bluray-720p, hdtv-1080p, webrip-1080p, webdl-1080p, bluray-1080p, remux-1080p, disc-1080p, hdtv-2160p, webrip-2160p, webdl-2160p, bluray-2160p, remux-2160p, disc-2160p, audio-unknown, mp3-low, mp3-96, mp3-128, mp3-160, wma, mp3-192, aac-192, vorbis, mp3-vbr-v2, mp3-224, mp3-256, aac-256, aac-vbr, opus, mp3-vbr-v0, mp3-320, aac-320, wav, ape, wavpack, alac, flac, alac-24, flac-24, ebook-unknown, ebook-pdf, ebook-mobi, ebook-azw3, ebook-epub, audiobook-unknown, audiobook-mp3-low, audiobook-mp3, audiobook-m4b, audiobook-flac. |
| `qualityProfiles.<name>.cutoff` | — | `LOOTARR_QUALITYPROFILES_<NAME>_CUTOFF` | `--qualityProfiles.<name>.cutoff=` | yes | Upgrades stop once a file has this quality (or one ranked the same or higher). One of: unknown, cam, telesync, telecine, screener, dvd, sdtv, webrip-480p, webdl-480p, bluray-480p, bluray-576p, hdtv-720p, webrip-720p, webdl-720p, bluray-720p, hdtv-1080p, webrip-1080p, webdl-1080p, bluray-1080p, remux-1080p, disc-1080p, hdtv-2160p, webrip-2160p, webdl-2160p, bluray-2160p, remux-2160p, disc-2160p, audio-unknown, mp3-low, mp3-96, mp3-128, mp3-160, wma, mp3-192, aac-192, vorbis, mp3-vbr-v2, mp3-224, mp3-256, aac-256, aac-vbr, opus, mp3-vbr-v0, mp3-320, aac-320, wav, ape, wavpack, alac, flac, alac-24, flac-24, ebook-unknown, ebook-pdf, ebook-mobi, ebook-azw3, ebook-epub, audiobook-unknown, audiobook-mp3-low, audiobook-mp3, audiobook-m4b, audiobook-flac. |
| `qualityProfiles.<name>.upgrades` | `true` | `LOOTARR_QUALITYPROFILES_<NAME>_UPGRADES` | `--qualityProfiles.<name>.upgrades=` | yes | Replace files with better releases until the cutoff and the cutoff format score are met. true or false. |
| `qualityProfiles.<name>.formats.<n>.format` | — | `LOOTARR_QUALITYPROFILES_<NAME>_FORMATS_<N>_FORMAT` | `--qualityProfiles.<name>.formats.<n>.format=` | yes | Key of a custom format. |
| `qualityProfiles.<name>.formats.<n>.score` | `0` | `LOOTARR_QUALITYPROFILES_<NAME>_FORMATS_<N>_SCORE` | `--qualityProfiles.<name>.formats.<n>.score=` | yes | Points a match adds (negative to penalise). |
| `qualityProfiles.<name>.formats.<n>.reject` | `false` | `LOOTARR_QUALITYPROFILES_<NAME>_FORMATS_<N>_REJECT` | `--qualityProfiles.<name>.formats.<n>.reject=` | yes | Reject every release matching this format, whatever the scores. true or false. |
| `qualityProfiles.<name>.minFormatScore` | `0` | `LOOTARR_QUALITYPROFILES_<NAME>_MINFORMATSCORE` | `--qualityProfiles.<name>.minFormatScore=` | yes | Releases scoring below this are rejected. |
| `qualityProfiles.<name>.cutoffFormatScore` | `0` | `LOOTARR_QUALITYPROFILES_<NAME>_CUTOFFFORMATSCORE` | `--qualityProfiles.<name>.cutoffFormatScore=` | yes | Upgrades continue until a file scores at least this (and has the cutoff quality). |
| `qualityProfiles.<name>.minUpgradeFormatScore` | `1` | `LOOTARR_QUALITYPROFILES_<NAME>_MINUPGRADEFORMATSCORE` | `--qualityProfiles.<name>.minUpgradeFormatScore=` | yes | Smallest score gain that counts as an upgrade at the same quality. |
| `qualityProfiles.<name>.sizes.<n>.quality` | — | `LOOTARR_QUALITYPROFILES_<NAME>_SIZES_<N>_QUALITY` | `--qualityProfiles.<name>.sizes.<n>.quality=` | yes | An allowed quality id. One of: unknown, cam, telesync, telecine, screener, dvd, sdtv, webrip-480p, webdl-480p, bluray-480p, bluray-576p, hdtv-720p, webrip-720p, webdl-720p, bluray-720p, hdtv-1080p, webrip-1080p, webdl-1080p, bluray-1080p, remux-1080p, disc-1080p, hdtv-2160p, webrip-2160p, webdl-2160p, bluray-2160p, remux-2160p, disc-2160p, audio-unknown, mp3-low, mp3-96, mp3-128, mp3-160, wma, mp3-192, aac-192, vorbis, mp3-vbr-v2, mp3-224, mp3-256, aac-256, aac-vbr, opus, mp3-vbr-v0, mp3-320, aac-320, wav, ape, wavpack, alac, flac, alac-24, flac-24, ebook-unknown, ebook-pdf, ebook-mobi, ebook-azw3, ebook-epub, audiobook-unknown, audiobook-mp3-low, audiobook-mp3, audiobook-m4b, audiobook-flac. |
| `qualityProfiles.<name>.sizes.<n>.min` | — | `LOOTARR_QUALITYPROFILES_<NAME>_SIZES_<N>_MIN` | `--qualityProfiles.<name>.sizes.<n>.min=` | yes | Smallest size in MB per minute. |
| `qualityProfiles.<name>.sizes.<n>.preferred` | — | `LOOTARR_QUALITYPROFILES_<NAME>_SIZES_<N>_PREFERRED` | `--qualityProfiles.<name>.sizes.<n>.preferred=` | yes | Size aimed for in MB per minute; 0 uses the global preferred size. |
| `qualityProfiles.<name>.sizes.<n>.max` | — | `LOOTARR_QUALITYPROFILES_<NAME>_SIZES_<N>_MAX` | `--qualityProfiles.<name>.sizes.<n>.max=` | yes | Largest size in MB per minute; must be above min. |
| `qualityProfiles.<name>.allowDiscImage` | `false` | `LOOTARR_QUALITYPROFILES_<NAME>_ALLOWDISCIMAGE` | `--qualityProfiles.<name>.allowDiscImage=` | yes | Allow full disc images (ISO, BDMV). true or false. |
| `qualityProfiles.<name>.allow3D` | `false` | `LOOTARR_QUALITYPROFILES_<NAME>_ALLOW3D` | `--qualityProfiles.<name>.allow3D=` | yes | Allow 3D releases. true or false. |
| `naming.tv.rename` | `true` | `LOOTARR_NAMING_TV_RENAME` | `--naming.tv.rename=` | yes | Rename imported files with the file template; false keeps each file's own name inside the item's folder. true or false. |
| `naming.tv.colon` | `smart` | `LOOTARR_NAMING_TV_COLON` | `--naming.tv.colon=` | yes | What replaces a colon in names: delete drops it, dash writes -, spaceDash writes " - ", smart writes " - " after a word and drops it between digits. One of: delete, dash, spaceDash, smart. |
| `naming.tv.seriesFolder` | `{Series Title}{ (Release Year)}` | `LOOTARR_NAMING_TV_SERIESFOLDER` | `--naming.tv.seriesFolder=` | yes | Folder of a series added from now on, inside its root folder. |
| `naming.tv.seasonFolder` | `Season {Season}` | `LOOTARR_NAMING_TV_SEASONFOLDER` | `--naming.tv.seasonFolder=` | yes | Season folder inside the series folder (series that use season folders). |
| `naming.tv.episodeFile` | `{Series Title} - S{Season}E{Episode}{ - Episode Title}{ [Quality Full]}` | `LOOTARR_NAMING_TV_EPISODEFILE` | `--naming.tv.episodeFile=` | yes | Name of an imported episode file, without the extension. |
| `naming.movie.rename` | `true` | `LOOTARR_NAMING_MOVIE_RENAME` | `--naming.movie.rename=` | yes | Rename imported files with the file template; false keeps each file's own name inside the item's folder. true or false. |
| `naming.movie.colon` | `smart` | `LOOTARR_NAMING_MOVIE_COLON` | `--naming.movie.colon=` | yes | What replaces a colon in names: delete drops it, dash writes -, spaceDash writes " - ", smart writes " - " after a word and drops it between digits. One of: delete, dash, spaceDash, smart. |
| `naming.movie.movieFolder` | `{Movie Title}{ (Release Year)}` | `LOOTARR_NAMING_MOVIE_MOVIEFOLDER` | `--naming.movie.movieFolder=` | yes | Folder of a movie added from now on, inside its root folder. |
| `naming.movie.movieFile` | `{Movie Title}{ (Release Year)}{ - Edition}{ [Quality Full]}{ - Release Group}` | `LOOTARR_NAMING_MOVIE_MOVIEFILE` | `--naming.movie.movieFile=` | yes | Name of an imported movie file, without the extension. |
| `naming.music.rename` | `true` | `LOOTARR_NAMING_MUSIC_RENAME` | `--naming.music.rename=` | yes | Rename imported files with the file template; false keeps each file's own name inside the item's folder. true or false. |
| `naming.music.colon` | `smart` | `LOOTARR_NAMING_MUSIC_COLON` | `--naming.music.colon=` | yes | What replaces a colon in names: delete drops it, dash writes -, spaceDash writes " - ", smart writes " - " after a word and drops it between digits. One of: delete, dash, spaceDash, smart. |
| `naming.music.artistFolder` | `{Artist Name}` | `LOOTARR_NAMING_MUSIC_ARTISTFOLDER` | `--naming.music.artistFolder=` | yes | Folder of an artist added from now on, inside its root folder. |
| `naming.music.albumFolder` | `{Album Title}{ (Release Year)}` | `LOOTARR_NAMING_MUSIC_ALBUMFOLDER` | `--naming.music.albumFolder=` | yes | Album folder inside the artist folder. |
| `naming.music.trackFile` | `{Artist Name} - {Album Title} - {Track} - {Track Title}` | `LOOTARR_NAMING_MUSIC_TRACKFILE` | `--naming.music.trackFile=` | yes | Name of an imported track file, without the extension. |
| `naming.book.rename` | `true` | `LOOTARR_NAMING_BOOK_RENAME` | `--naming.book.rename=` | yes | Rename imported files with the file template; false keeps each file's own name inside the item's folder. true or false. |
| `naming.book.colon` | `smart` | `LOOTARR_NAMING_BOOK_COLON` | `--naming.book.colon=` | yes | What replaces a colon in names: delete drops it, dash writes -, spaceDash writes " - ", smart writes " - " after a word and drops it between digits. One of: delete, dash, spaceDash, smart. |
| `naming.book.authorFolder` | `{Author Name}` | `LOOTARR_NAMING_BOOK_AUTHORFOLDER` | `--naming.book.authorFolder=` | yes | Folder of an author added from now on, inside its root folder. |
| `naming.book.bookFolder` | `{Book Title}{ (Release Year)}` | `LOOTARR_NAMING_BOOK_BOOKFOLDER` | `--naming.book.bookFolder=` | yes | Book folder inside the author folder. |
| `naming.book.bookFile` | `{Author Name} - {Book Title}{ - Part}` | `LOOTARR_NAMING_BOOK_BOOKFILE` | `--naming.book.bookFile=` | yes | Name of an imported ebook or audiobook part, without the extension. |
| `automation.rules.<name>.mode` | — | `LOOTARR_AUTOMATION_RULES_<NAME>_MODE` | `--automation.rules.<name>.mode=` | yes | off never runs the rule, dry-run only records what it would do, live acts; leave unset to keep the rule's own default. Try dry-run first. One of: off, dry-run, live. |
| `automation.rotation.mode` | `off` | `LOOTARR_AUTOMATION_ROTATION_MODE` | `--automation.rotation.mode=` | yes | off leaves the queue alone, dry-run logs what it would move, live moves torrents in the client queue. One of: off, dry-run, live. |
| `automation.rotation.band` | `10` | `LOOTARR_AUTOMATION_ROTATION_BAND` | `--automation.rotation.band=` | yes | How many torrents the client downloads at once; set it to the client's own active-download limit. |
| `automation.rotation.probeShare` | `0.1` | `LOOTARR_AUTOMATION_ROTATION_PROBESHARE` | `--automation.rotation.probeShare=` | yes | Part of the band kept for trials of waiting torrents (at least one slot). |
| `automation.niceIndexing.enabled` | `true` | `LOOTARR_AUTOMATION_NICEINDEXING_ENABLED` | `--automation.niceIndexing.enabled=` | yes | Off: monitoring starts no search, answers are neither kept nor reused and series are not searched as a whole. true or false. |
| `automation.niceIndexing.quietFor` | `30s` | `LOOTARR_AUTOMATION_NICEINDEXING_QUIETFOR` | `--automation.niceIndexing.quietFor=` | yes | How long a search started by monitoring waits for more clicks on the same series or artist. A duration such as 90s, 15m or 2h. |
| `automation.niceIndexing.waitAtMost` | `2m0s` | `LOOTARR_AUTOMATION_NICEINDEXING_WAITATMOST` | `--automation.niceIndexing.waitAtMost=` | yes | The longest a search started by monitoring waits after the first click. A duration such as 90s, 15m or 2h. |
| `automation.niceIndexing.keepResults` | `24h0m0s` | `LOOTARR_AUTOMATION_NICEINDEXING_KEEPRESULTS` | `--automation.niceIndexing.keepResults=` | yes | How long an indexer's answer is kept and used instead of asking again; interactive search can always ask anew. A duration such as 90s, 15m or 2h. |
| `automation.niceIndexing.maxResults` | `2000` | `LOOTARR_AUTOMATION_NICEINDEXING_MAXRESULTS` | `--automation.niceIndexing.maxResults=` | yes | The most indexer answers kept; the oldest go first. |
| `automation.niceIndexing.seriesResults` | `300` | `LOOTARR_AUTOMATION_NICEINDEXING_SERIESRESULTS` | `--automation.niceIndexing.seriesResults=` | yes | The most releases a whole-series search asks for; a longer answer is not complete and the seasons are searched one by one. |
| `automation.niceIndexing.refreshSwarmAfter` | `1h0m0s` | `LOOTARR_AUTOMATION_NICEINDEXING_REFRESHSWARMAFTER` | `--automation.niceIndexing.refreshSwarmAfter=` | yes | Age of a kept answer after which the seeders of its public torrents are asked from their trackers before it is used. A duration such as 90s, 15m or 2h. |
| `automation.repeatedFailures.limit` | `3` | `LOOTARR_AUTOMATION_REPEATEDFAILURES_LIMIT` | `--automation.repeatedFailures.limit=` | yes | How many failed downloads or imports of one item within the window stop automatic grabs for it; 0 never stops them. |
| `automation.repeatedFailures.window` | `24h0m0s` | `LOOTARR_AUTOMATION_REPEATEDFAILURES_WINDOW` | `--automation.repeatedFailures.window=` | yes | The time span in which those failures are counted. A duration such as 90s, 15m or 2h. |
| `automation.torrentLifecycle.interval` | `15m0s` | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_INTERVAL` | `--automation.torrentLifecycle.interval=` | yes | How often the download clients are checked; at least 5m. A duration such as 90s, 15m or 2h. |
| `automation.torrentLifecycle.compareRate` | `64MiB` | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_COMPARERATE` | `--automation.torrentLifecycle.compareRate=` | yes | Most bytes read per second when a torrent's files are compared with library files of the same size, with a unit such as 64MiB. |
| `automation.torrentLifecycle.compareBudget` | `32GiB` | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_COMPAREBUDGET` | `--automation.torrentLifecycle.compareBudget=` | yes | Most bytes compared in one check, with a unit such as 32GiB; 0 compares no file contents, so files that only match in size wait as checking. |
| `automation.torrentLifecycle.exportsPerRun` | `100` | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_EXPORTSPERRUN` | `--automation.torrentLifecycle.exportsPerRun=` | yes | Most torrent files copied from the clients into the archive in one check, from 0 to 1000; the rest follow in later checks. |
| `automation.torrentLifecycle.seedRules.<n>.tracker` | — | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_SEEDRULES_<N>_TRACKER` | `--automation.torrentLifecycle.seedRules.<n>.tracker=` | yes | Host name of the tracker, for example tracker.example.org; its sub-domains match too. |
| `automation.torrentLifecycle.seedRules.<n>.time` | — | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_SEEDRULES_<N>_TIME` | `--automation.torrentLifecycle.seedRules.<n>.time=` | yes | Seeding time the tracker asks for, for example 72h; leave empty for none. A duration such as 90s, 15m or 2h. |
| `automation.torrentLifecycle.seedRules.<n>.ratio` | — | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_SEEDRULES_<N>_RATIO` | `--automation.torrentLifecycle.seedRules.<n>.ratio=` | yes | Share ratio the tracker asks for, for example 1.0; leave empty for none. |
| `automation.torrentLifecycle.clients.<name>.autoRemove` | `true` | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_CLIENTS_<NAME>_AUTOREMOVE` | `--automation.torrentLifecycle.clients.<name>.autoRemove=` | yes | Remove imported torrents once the client stops seeding them, and torrents lootarr gave up on; false leaves removal to you. true or false. |
| `automation.torrentLifecycle.clients.<name>.removeRedundant` | `true` | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_CLIENTS_<NAME>_REMOVEREDUNDANT` | `--automation.torrentLifecycle.clients.<name>.removeRedundant=` | yes | Also remove finished downloads lootarr does not need because the library already has the episode, album or movie at the same or a better quality, with their files; only when autoRemove is on too. true or false. |
| `automation.torrentLifecycle.clients.<name>.keepSeeding.<n>` | — | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_CLIENTS_<NAME>_KEEPSEEDING_<N>` | `--automation.torrentLifecycle.clients.<name>.keepSeeding.<n>=` | yes | Client categories lootarr never removes on its own; leave empty for lan and lootarr-share. lootarr-share, the category of torrents shared with federation peers, is always kept. |
| `automation.torrentLifecycle.clients.<name>.seedQueueLimit` | `client` | `LOOTARR_AUTOMATION_TORRENTLIFECYCLE_CLIENTS_<NAME>_SEEDQUEUELIMIT` | `--automation.torrentLifecycle.clients.<name>.seedQueueLimit=` | yes | How long an imported torrent may wait for a seeding slot before it counts as stopped: client uses the client's own seeding time limit, off never counts waiting as stopped, or a duration of at least 1h such as 48h. |
| `automation.priority.max` | `3` | `LOOTARR_AUTOMATION_PRIORITY_MAX` | `--automation.priority.max=` | yes | How many downloads may be prioritised at once. |
| `import.scanInterval` | `12h0m0s` | `LOOTARR_IMPORT_SCANINTERVAL` | `--import.scanInterval=` | yes | How often lootarr looks through your root folders for files that belong to no item (Library › Unmapped files); 0 scans only when you press Scan now. A duration such as 90s, 15m or 2h. |
| `import.waitForStorage` | `true` | `LOOTARR_IMPORT_WAITFORSTORAGE` | `--import.waitForStorage=` | yes | When a root folder, a download folder or the peer staging folder is unmounted or does not answer, lootarr waits: it pauses the downloads that need it, holds imports, searches and scans, and goes on by itself once the folder has been back for two minutes. Turn it off to go on regardless. true or false. |
| `legacy.sonarr.enabled` | `false` | `LOOTARR_LEGACY_SONARR_ENABLED` | `--legacy.sonarr.enabled=` | yes | Turn on to let request managers and dashboards use this API; they sign in with the lootarr API key. true or false. |
| `legacy.radarr.enabled` | `false` | `LOOTARR_LEGACY_RADARR_ENABLED` | `--legacy.radarr.enabled=` | yes | Turn on to let request managers and dashboards use this API; they sign in with the lootarr API key. true or false. |
| `legacy.lidarr.enabled` | `false` | `LOOTARR_LEGACY_LIDARR_ENABLED` | `--legacy.lidarr.enabled=` | yes | Turn on to let request managers and dashboards use this API; they sign in with the lootarr API key. true or false. |
| `legacy.prowlarr.enabled` | `false` | `LOOTARR_LEGACY_PROWLARR_ENABLED` | `--legacy.prowlarr.enabled=` | yes | Turn on to let request managers and dashboards use this API; they sign in with the lootarr API key. true or false. |
| `mcp.enabled` | `false` | `LOOTARR_MCP_ENABLED` | `--mcp.enabled=` | yes | Serve the MCP endpoint (authenticated with the lootarr API key or the read-only key). true or false. |
| `mcp.scope` | `read` | `LOOTARR_MCP_SCOPE` | `--mcp.scope=` | yes | read: only tools that change nothing; write: also tools that add, search, monitor or remove. One of: read, write. |
| `mcp.tools.<n>` | — | `LOOTARR_MCP_TOOLS_<N>` | `--mcp.tools.<n>=` | yes | A tool to expose by name, e.g. find_media; leave the list empty to expose every tool the scope allows. |
| `mcp.rateLimit` | `60` | `LOOTARR_MCP_RATELIMIT` | `--mcp.rateLimit=` | yes | Most MCP calls per minute per API key; 0 means no limit. |
| `mcp.allowedOrigins.<n>` | — | `LOOTARR_MCP_ALLOWEDORIGINS_<N>` | `--mcp.allowedOrigins.<n>=` | yes | A browser origin allowed to call the endpoint besides the server's own, as scheme://host[:port], e.g. http://localhost:6274. |
| `profileProviders.<name>.type` | — | `LOOTARR_PROFILEPROVIDERS_<NAME>_TYPE` | `--profileProviders.<name>.type=` | yes | Which plugin this entry uses; its own settings are listed per plugin. |
| `profileProviders.<name>.name` | — | `LOOTARR_PROFILEPROVIDERS_<NAME>_NAME` | `--profileProviders.<name>.name=` | yes | Name shown in the web UI. |
| `profileProviders.<name>.enabled` | `true` | `LOOTARR_PROFILEPROVIDERS_<NAME>_ENABLED` | `--profileProviders.<name>.enabled=` | yes | Set to false to keep the entry but stop using it. true or false. |
| `profileProviders.<name>.applyUpdates` | `ask` | `LOOTARR_PROFILEPROVIDERS_<NAME>_APPLYUPDATES` | `--profileProviders.<name>.applyUpdates=` | yes | What happens when a plugin update or a lootarr upgrade changes the generated formats and profiles: ask waits for you to apply them, auto applies new and changed ones (removals still wait). Changes made here in the config file always apply. One of: ask, auto. |
| `profileProviders.<name>.<setting>` | — | `LOOTARR_PROFILEPROVIDERS_<NAME>_<SETTING>` | `--profileProviders.<name>.<setting>=` | yes | Settings of the chosen profile provider plugin; each plugin's settings are listed below. |
| `migration.sources.<name>.type` | — | `LOOTARR_MIGRATION_SOURCES_<NAME>_TYPE` | `--migration.sources.<name>.type=` | yes | Which app this installation is. One of: sonarr, radarr, lidarr, prowlarr. |
| `migration.sources.<name>.url` | — | `LOOTARR_MIGRATION_SOURCES_<NAME>_URL` | `--migration.sources.<name>.url=` | yes | Base address of the installation as lootarr reaches it, for example http://sonarr:8989. |
| `migration.sources.<name>.apiKey` | (secret, unset) | `LOOTARR_MIGRATION_SOURCES_<NAME>_APIKEY` | `--migration.sources.<name>.apiKey=` | yes | The installation's API key, shown in its own settings; a reference keeps it out of the file. lootarr only reads with it and never shows it. Give the value, ${env:NAME} or ${file:/path}. |
| `federation.enabled` | `false` | `LOOTARR_FEDERATION_ENABLED` | `--federation.enabled=` | yes | Turn federation on; nothing runs while it is off. Needs node.id and at least one peer. true or false. |
| `federation.node.id` | — | `LOOTARR_FEDERATION_NODE_ID` | `--federation.node.id=` | yes | Short stable id of this instance (lower-case letters and digits, starting with a letter); fixed after the first enable, so keep it for good. |
| `federation.node.name` | — | `LOOTARR_FEDERATION_NODE_NAME` | `--federation.node.name=` | yes | Name shown for this instance in history and the web UI. |
| `federation.mode` | `observed-remove` | `LOOTARR_FEDERATION_MODE` | `--federation.mode=` | yes | How removals travel: observed-remove shares removals, grow-only only ever adds. One of: observed-remove, grow-only. |
| `federation.bootstrap` | `all` | `LOOTARR_FEDERATION_BOOTSTRAP` | `--federation.bootstrap=` | yes | What a newly connected peer receives: all shares the whole wanted list, new only items added from now on. One of: all, new. |
| `federation.pushDelay` | `2s` | `LOOTARR_FEDERATION_PUSHDELAY` | `--federation.pushDelay=` | yes | How long changes are gathered before they are sent to peers; up to 5s. A duration such as 90s, 15m or 2h. |
| `federation.syncInterval` | `5m0s` | `LOOTARR_FEDERATION_SYNCINTERVAL` | `--federation.syncInterval=` | yes | How often each peer is compared in full to catch anything a push missed. A duration such as 90s, 15m or 2h. |
| `federation.hintWait` | `10m0s` | `LOOTARR_FEDERATION_HINTWAIT` | `--federation.hintWait=` | yes | How long a replicated item waits for a peer's hint about where it was found before lootarr searches for it. A duration such as 90s, 15m or 2h. |
| `federation.searchesPerHour` | `30` | `LOOTARR_FEDERATION_SEARCHESPERHOUR` | `--federation.searchesPerHour=` | yes | Most first searches per hour for items replicated from peers. |
| `federation.alertAfter` | `1h0m0s` | `LOOTARR_FEDERATION_ALERTAFTER` | `--federation.alertAfter=` | yes | How long a peer may stay unreachable before its health shows as failing. A duration such as 90s, 15m or 2h. |
| `federation.apply.<name>.tags.<n>` | — | `LOOTARR_FEDERATION_APPLY_<NAME>_TAGS_<N>` | `--federation.apply.<name>.tags.<n>=` | yes | Apply only replicated items carrying one of these tags; leave empty to apply every item of the kind. |
| `federation.transfers.stagingDir` | — | `LOOTARR_FEDERATION_TRANSFERS_STAGINGDIR` | `--federation.transfers.stagingDir=` | yes | Folder files fetched from peers land in before import; leave empty to use peer-downloads inside the data folder. It must not lie inside a root folder. |
| `federation.transfers.maxUploads` | `2` | `LOOTARR_FEDERATION_TRANSFERS_MAXUPLOADS` | `--federation.transfers.maxUploads=` | yes | Most files served to peers at the same time. |
| `federation.transfers.uploadLimit` | `0` | `LOOTARR_FEDERATION_TRANSFERS_UPLOADLIMIT` | `--federation.transfers.uploadLimit=` | yes | Most bytes per second served to all peers together; 0 means no limit. |
| `federation.transfers.maxDownloads` | `2` | `LOOTARR_FEDERATION_TRANSFERS_MAXDOWNLOADS` | `--federation.transfers.maxDownloads=` | yes | Most transfers from peers running at the same time; the others wait in line. A transfer also waits while the staging folder lacks room for it. |
| `federation.peers.<name>.name` | — | `LOOTARR_FEDERATION_PEERS_<NAME>_NAME` | `--federation.peers.<name>.name=` | yes | Name shown for this peer. |
| `federation.peers.<name>.url` | — | `LOOTARR_FEDERATION_PEERS_<NAME>_URL` | `--federation.peers.<name>.url=` | yes | Address of the peer's lootarr, https unless insecureLan allows http inside a private network. |
| `federation.peers.<name>.token` | (secret, unset) | `LOOTARR_FEDERATION_PEERS_<NAME>_TOKEN` | `--federation.peers.<name>.token=` | yes | Shared secret both instances use for each other; the same value on both nodes and different for every peer. Give the value, ${env:NAME} or ${file:/path}. |
| `federation.peers.<name>.kinds.<n>` | — | `LOOTARR_FEDERATION_PEERS_<NAME>_KINDS_<N>` | `--federation.peers.<name>.kinds.<n>=` | yes | Kinds shared with this peer. One of: movie, tv, music, book. |
| `federation.peers.<name>.insecureLan` | `false` | `LOOTARR_FEDERATION_PEERS_<NAME>_INSECURELAN` | `--federation.peers.<name>.insecureLan=` | yes | Allow an http address when the peer is on a loopback or private network address. true or false. |
| `federation.peers.<name>.fallback.stalled` | `automatic` | `LOOTARR_FEDERATION_PEERS_<NAME>_FALLBACK_STALLED` | `--federation.peers.<name>.fallback.stalled=` | yes | What happens when a local download stalls and the peer has the item: off ignores it, automatic fetches from the peer, manual offers it. One of: off, automatic, manual. |
| `federation.peers.<name>.fallback.notFound` | `manual` | `LOOTARR_FEDERATION_PEERS_<NAME>_FALLBACK_NOTFOUND` | `--federation.peers.<name>.fallback.notFound=` | yes | What happens when searches keep finding nothing and the peer has the item: off ignores it, automatic fetches from the peer, manual offers it. One of: off, automatic, manual. |
| `federation.peers.<name>.fallback.held` | `automatic` | `LOOTARR_FEDERATION_PEERS_<NAME>_FALLBACK_HELD` | `--federation.peers.<name>.fallback.held=` | yes | What happens to wanted items this peer already has: automatic fetches them from the peer (existing gaps first, then whatever is still missing an hour after it arrives), off leaves them to searches. One of: off, automatic. |
| `federation.peers.<name>.fallback.afterMisses` | `3` | `LOOTARR_FEDERATION_PEERS_<NAME>_FALLBACK_AFTERMISSES` | `--federation.peers.<name>.fallback.afterMisses=` | yes | Searches without a result before a not-found fallback applies. |
| `federation.peers.<name>.fallback.downloadLimit` | `0` | `LOOTARR_FEDERATION_PEERS_<NAME>_FALLBACK_DOWNLOADLIMIT` | `--federation.peers.<name>.fallback.downloadLimit=` | yes | Most bytes per second for transfers from this peer; 0 means no limit. |
| `federation.peers.<name>.fallback.window` | — | `LOOTARR_FEDERATION_PEERS_<NAME>_FALLBACK_WINDOW` | `--federation.peers.<name>.fallback.window=` | yes | Local time span transfers may run in, as HH:MM-HH:MM (may wrap past midnight); leave empty for any time. |
| `indexers.<name>.type` | — | `LOOTARR_INDEXERS_<NAME>_TYPE` | `--indexers.<name>.type=` | yes | Which plugin this entry uses; its own settings are listed per plugin. One of: knaben, thepiratebay, torznab. |
| `indexers.<name>.name` | — | `LOOTARR_INDEXERS_<NAME>_NAME` | `--indexers.<name>.name=` | yes | Name shown in the web UI. |
| `indexers.<name>.enabled` | `true` | `LOOTARR_INDEXERS_<NAME>_ENABLED` | `--indexers.<name>.enabled=` | yes | Set to false to keep the entry but stop using it. true or false. |
| `indexers.<name>.queryLimit` | `0` | `LOOTARR_INDEXERS_<NAME>_QUERYLIMIT` | `--indexers.<name>.queryLimit=` | yes | Most searches sent to this indexer per queryLimitPer, for sites that limit API use; 0 means no limit. Past the limit the indexer is skipped until the window frees up. |
| `indexers.<name>.queryLimitPer` | `day` | `LOOTARR_INDEXERS_<NAME>_QUERYLIMITPER` | `--indexers.<name>.queryLimitPer=` | yes | Whether queryLimit counts per hour or per day. One of: hour, day. |
| `indexers.<name>.<setting>` | — | `LOOTARR_INDEXERS_<NAME>_<SETTING>` | `--indexers.<name>.<setting>=` | yes | Settings of the chosen indexer plugin; each plugin's settings are listed below. |
| `downloadClients.<name>.type` | — | `LOOTARR_DOWNLOADCLIENTS_<NAME>_TYPE` | `--downloadClients.<name>.type=` | yes | Which plugin this entry uses; its own settings are listed per plugin. One of: qbittorrent, sabnzbd. |
| `downloadClients.<name>.name` | — | `LOOTARR_DOWNLOADCLIENTS_<NAME>_NAME` | `--downloadClients.<name>.name=` | yes | Name shown in the web UI. |
| `downloadClients.<name>.enabled` | `true` | `LOOTARR_DOWNLOADCLIENTS_<NAME>_ENABLED` | `--downloadClients.<name>.enabled=` | yes | Set to false to keep the entry but stop using it. true or false. |
| `downloadClients.<name>.<setting>` | — | `LOOTARR_DOWNLOADCLIENTS_<NAME>_<SETTING>` | `--downloadClients.<name>.<setting>=` | yes | Settings of the chosen download client plugin; each plugin's settings are listed below. |
| `metadata.<name>.type` | — | `LOOTARR_METADATA_<NAME>_TYPE` | `--metadata.<name>.type=` | yes | Which plugin this entry uses; its own settings are listed per plugin. One of: musicbrainz, openlibrary, tmdb. |
| `metadata.<name>.name` | — | `LOOTARR_METADATA_<NAME>_NAME` | `--metadata.<name>.name=` | yes | Name shown in the web UI. |
| `metadata.<name>.enabled` | `true` | `LOOTARR_METADATA_<NAME>_ENABLED` | `--metadata.<name>.enabled=` | yes | Set to false to keep the entry but stop using it. true or false. |
| `metadata.<name>.<setting>` | — | `LOOTARR_METADATA_<NAME>_<SETTING>` | `--metadata.<name>.<setting>=` | yes | Settings of the chosen metadata plugin; each plugin's settings are listed below. |
| `mediaServers.<name>.type` | — | `LOOTARR_MEDIASERVERS_<NAME>_TYPE` | `--mediaServers.<name>.type=` | yes | Which plugin this entry uses; its own settings are listed per plugin. One of: plex. |
| `mediaServers.<name>.name` | — | `LOOTARR_MEDIASERVERS_<NAME>_NAME` | `--mediaServers.<name>.name=` | yes | Name shown in the web UI. |
| `mediaServers.<name>.enabled` | `true` | `LOOTARR_MEDIASERVERS_<NAME>_ENABLED` | `--mediaServers.<name>.enabled=` | yes | Set to false to keep the entry but stop using it. true or false. |
| `mediaServers.<name>.<setting>` | — | `LOOTARR_MEDIASERVERS_<NAME>_<SETTING>` | `--mediaServers.<name>.<setting>=` | yes | Settings of the chosen media server plugin; each plugin's settings are listed below. |
| `notifications.<name>.type` | — | `LOOTARR_NOTIFICATIONS_<NAME>_TYPE` | `--notifications.<name>.type=` | yes | Which plugin this entry uses; its own settings are listed per plugin. One of: native, shoutrrr. |
| `notifications.<name>.name` | — | `LOOTARR_NOTIFICATIONS_<NAME>_NAME` | `--notifications.<name>.name=` | yes | Name shown in the web UI. |
| `notifications.<name>.enabled` | `true` | `LOOTARR_NOTIFICATIONS_<NAME>_ENABLED` | `--notifications.<name>.enabled=` | yes | Set to false to keep the entry but stop using it. true or false. |
| `notifications.<name>.template.title` | — | `LOOTARR_NOTIFICATIONS_<NAME>_TEMPLATE_TITLE` | `--notifications.<name>.template.title=` | yes | Message title as a template, for example [lootarr] {{.Title}}; leave empty for the built-in title. |
| `notifications.<name>.template.body` | — | `LOOTARR_NOTIFICATIONS_<NAME>_TEMPLATE_BODY` | `--notifications.<name>.template.body=` | yes | Message text as a template; leave empty for the built-in text. |
| `notifications.<name>.on.<n>` | — | `LOOTARR_NOTIFICATIONS_<NAME>_ON_<N>` | `--notifications.<name>.on.<n>=` | yes | Which events send a message; leave empty for grab, import, upgrade, downloadFailed, importFailed and manualAction. One of: grab, import, upgrade, rename, delete, itemAdded, itemDeleted, downloadFailed, importFailed, manualAction, health, automation, config. |
| `notifications.<name>.<setting>` | — | `LOOTARR_NOTIFICATIONS_<NAME>_<SETTING>` | `--notifications.<name>.<setting>=` | yes | Settings of the chosen notification plugin; each plugin's settings are listed below. |
| `sources.<name>.type` | — | `LOOTARR_SOURCES_<NAME>_TYPE` | `--sources.<name>.type=` | yes | Which plugin this entry uses; its own settings are listed per plugin. One of: mechanicalwavescloud, trubadurcamp. |
| `sources.<name>.name` | — | `LOOTARR_SOURCES_<NAME>_NAME` | `--sources.<name>.name=` | yes | Name shown in the web UI. |
| `sources.<name>.enabled` | `true` | `LOOTARR_SOURCES_<NAME>_ENABLED` | `--sources.<name>.enabled=` | yes | Set to false to keep the entry but stop using it. true or false. |
| `sources.<name>.<setting>` | — | `LOOTARR_SOURCES_<NAME>_<SETTING>` | `--sources.<name>.<setting>=` | yes | Settings of the chosen source plugin; each plugin's settings are listed below. |
| `chatbots.<name>.type` | — | `LOOTARR_CHATBOTS_<NAME>_TYPE` | `--chatbots.<name>.type=` | yes | Which plugin this entry uses; its own settings are listed per plugin. |
| `chatbots.<name>.name` | — | `LOOTARR_CHATBOTS_<NAME>_NAME` | `--chatbots.<name>.name=` | yes | Name shown in the web UI. |
| `chatbots.<name>.enabled` | `true` | `LOOTARR_CHATBOTS_<NAME>_ENABLED` | `--chatbots.<name>.enabled=` | yes | Set to false to keep the entry but stop using it. true or false. |
| `chatbots.<name>.<setting>` | — | `LOOTARR_CHATBOTS_<NAME>_<SETTING>` | `--chatbots.<name>.<setting>=` | yes | Settings of the chosen chat bot plugin; each plugin's settings are listed below. |

## Plugin settings

Each entry under a connection section names its plugin with `type`; the plugin adds the settings below to that entry.

### Indexer plugins (`indexers`)

#### Knaben (`type: knaben`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `indexers.<name>.baseUrl` | `https://api.knaben.org/` | `LOOTARR_INDEXERS_<NAME>_BASEURL` | `--indexers.<name>.baseUrl=` | yes | Address of the site. Change it only when the site moves. |
| `indexers.<name>.hideUnsafe` | `true` | `LOOTARR_INDEXERS_<NAME>_HIDEUNSAFE` | `--indexers.<name>.hideUnsafe=` | yes | Leave out results the service marks as unsafe. true or false. |
| `indexers.<name>.priority` | `25` | `LOOTARR_INDEXERS_<NAME>_PRIORITY` | `--indexers.<name>.priority=` | yes | Lower numbers win when the same release is found on several indexers (1 to 50). |

#### The Pirate Bay (`type: thepiratebay`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `indexers.<name>.baseUrl` | `https://apibay.org/` | `LOOTARR_INDEXERS_<NAME>_BASEURL` | `--indexers.<name>.baseUrl=` | yes | Address of the site. Change it only when the site moves. |
| `indexers.<name>.priority` | `25` | `LOOTARR_INDEXERS_<NAME>_PRIORITY` | `--indexers.<name>.priority=` | yes | Lower numbers win when the same release is found on several indexers (1 to 50). |

#### Torznab (`type: torznab`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `indexers.<name>.url` | — | `LOOTARR_INDEXERS_<NAME>_URL` | `--indexers.<name>.url=` | yes | Base address of the Torznab indexer, for example http://jackett:9117/api/v2.0/indexers/yts/results/torznab for one Jackett indexer. Add each Jackett indexer on its own; its combined "all" address mixes their results and describes none of them. |
| `indexers.<name>.apiPath` | `/api` | `LOOTARR_INDEXERS_<NAME>_APIPATH` | `--indexers.<name>.apiPath=` | yes | Path appended to the address. Leave as /api unless the indexer documents another path; use an empty value when the address already ends in the API endpoint. |
| `indexers.<name>.apiKey` | (secret, unset) | `LOOTARR_INDEXERS_<NAME>_APIKEY` | `--indexers.<name>.apiKey=` | yes | API key issued by the indexer. Public indexers may not need one. Give the value, ${env:NAME} or ${file:/path}. |
| `indexers.<name>.categories.<name>` | `book=7000,3030 movie=2000 music=3000 tv=5000` | `LOOTARR_INDEXERS_<NAME>_CATEGORIES_<NAME>` | `--indexers.<name>.categories.<name>=` | yes | Torznab category ids to search for each media kind (movie, tv, music, book). Defaults use the standard parents 2000, 5000, 3000 and 7000, and 3030 for audiobooks. |
| `indexers.<name>.priority` | `25` | `LOOTARR_INDEXERS_<NAME>_PRIORITY` | `--indexers.<name>.priority=` | yes | Lower numbers win when the same release is found on several indexers (1 to 50). |

### Download client plugins (`downloadClients`)

#### qBittorrent (`type: qbittorrent`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `downloadClients.<name>.url` | — | `LOOTARR_DOWNLOADCLIENTS_<NAME>_URL` | `--downloadClients.<name>.url=` | yes | Address of the qBittorrent Web UI, for example http://qbittorrent:8080. A reverse-proxy sub-path is allowed. |
| `downloadClients.<name>.username` | — | `LOOTARR_DOWNLOADCLIENTS_<NAME>_USERNAME` | `--downloadClients.<name>.username=` | yes | Web UI user name. Leave empty when authentication is bypassed for this host. |
| `downloadClients.<name>.password` | (secret, unset) | `LOOTARR_DOWNLOADCLIENTS_<NAME>_PASSWORD` | `--downloadClients.<name>.password=` | yes | Web UI password. Give the value, ${env:NAME} or ${file:/path}. |
| `downloadClients.<name>.categories.<name>` | `book=books movie=movies music=music tv=tv` | `LOOTARR_DOWNLOADCLIENTS_<NAME>_CATEGORIES_<NAME>` | `--downloadClients.<name>.categories.<name>=` | yes | qBittorrent category used for each media kind (movie, tv, music, book). Imports only look at these categories. |
| `downloadClients.<name>.pathMap.<n>` | — | `LOOTARR_DOWNLOADCLIENTS_<NAME>_PATHMAP_<N>` | `--downloadClients.<name>.pathMap.<n>=` | yes | Needed when qBittorrent sees its download folders under other paths than lootarr (another host, or containers with different mounts). One remote=local entry per folder, for example /downloads=/mnt/media/downloads. The longest matching prefix wins. |

#### SABnzbd-compatible (`type: sabnzbd`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `downloadClients.<name>.url` | — | `LOOTARR_DOWNLOADCLIENTS_<NAME>_URL` | `--downloadClients.<name>.url=` | yes | Address of the SABnzbd web interface, for example http://sabnzbd:8080. A reverse-proxy sub-path is allowed. |
| `downloadClients.<name>.apiKey` | (secret, unset) | `LOOTARR_DOWNLOADCLIENTS_<NAME>_APIKEY` | `--downloadClients.<name>.apiKey=` | yes | The full API key from the SABnzbd general settings (not the NZB key). Give the value, ${env:NAME} or ${file:/path}. |
| `downloadClients.<name>.categories.<name>` | `book=books movie=movies music=music tv=tv` | `LOOTARR_DOWNLOADCLIENTS_<NAME>_CATEGORIES_<NAME>` | `--downloadClients.<name>.categories.<name>=` | yes | SABnzbd category used for each media kind (movie, tv, music, book). A missing category is created in SABnzbd. |
| `downloadClients.<name>.pathMap.<n>` | — | `LOOTARR_DOWNLOADCLIENTS_<NAME>_PATHMAP_<N>` | `--downloadClients.<name>.pathMap.<n>=` | yes | Needed when SABnzbd sees its folders under other paths than lootarr. One remote=local entry per folder, for example /downloads=/mnt/media/downloads. The longest matching prefix wins. |

### Metadata plugins (`metadata`)

#### MusicBrainz (`type: musicbrainz`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `metadata.<name>.baseUrl` | `https://musicbrainz.org/ws/2` | `LOOTARR_METADATA_<NAME>_BASEURL` | `--metadata.<name>.baseUrl=` | yes | Change this only to use a MusicBrainz mirror; a mirror may allow a higher request rate. |
| `metadata.<name>.contact` | `https://github.com/jrand0m/lootarr` | `LOOTARR_METADATA_<NAME>_CONTACT` | `--metadata.<name>.contact=` | yes | An address or URL sent with every request, as MusicBrainz asks of applications. |
| `metadata.<name>.requestsPerSecond` | `1` | `LOOTARR_METADATA_<NAME>_REQUESTSPERSECOND` | `--metadata.<name>.requestsPerSecond=` | yes | The public service allows one request per second; higher values only apply to a mirror. |

#### Open Library (`type: openlibrary`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `metadata.<name>.baseUrl` | `https://openlibrary.org` | `LOOTARR_METADATA_<NAME>_BASEURL` | `--metadata.<name>.baseUrl=` | yes | Change this only to use a mirror. |
| `metadata.<name>.coversUrl` | `https://covers.openlibrary.org` | `LOOTARR_METADATA_<NAME>_COVERSURL` | `--metadata.<name>.coversUrl=` | yes | Where cover images come from. |
| `metadata.<name>.contact` | `https://github.com/jrand0m/lootarr` | `LOOTARR_METADATA_<NAME>_CONTACT` | `--metadata.<name>.contact=` | yes | Sent with every request so the service can reach the operator. |
| `metadata.<name>.requestsPerSecond` | `1` | `LOOTARR_METADATA_<NAME>_REQUESTSPERSECOND` | `--metadata.<name>.requestsPerSecond=` | yes | Open Library itself is always asked at most once per second; higher values only apply to a mirror. |
| `metadata.<name>.refreshDays` | `30` | `LOOTARR_METADATA_<NAME>_REFRESHDAYS` | `--metadata.<name>.refreshDays=` | yes | How often each author's books are refreshed. |

#### TMDB (`type: tmdb`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `metadata.<name>.apiKey` | (secret, unset) | `LOOTARR_METADATA_<NAME>_APIKEY` | `--metadata.<name>.apiKey=` | yes | TMDB v3 API key, or the v4 read access token (a long value starting with eyJ). Both come from your TMDB account's API settings. Give the value, ${env:NAME} or ${file:/path}. |
| `metadata.<name>.language` | `en-US` | `LOOTARR_METADATA_<NAME>_LANGUAGE` | `--metadata.<name>.language=` | yes | Language of titles and overviews as an IETF tag, for example en-US or de-DE. |
| `metadata.<name>.region` | — | `LOOTARR_METADATA_<NAME>_REGION` | `--metadata.<name>.region=` | yes | Two-letter country code (for example US) whose cinema, digital and physical release dates are used. Empty uses the earliest date worldwide. |
| `metadata.<name>.baseUrl` | `https://api.themoviedb.org/3` | `LOOTARR_METADATA_<NAME>_BASEURL` | `--metadata.<name>.baseUrl=` | yes | Only change this to reach TMDB through a mirror or proxy. |

### Media server plugins (`mediaServers`)

#### Plex (`type: plex`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `mediaServers.<name>.url` | — | `LOOTARR_MEDIASERVERS_<NAME>_URL` | `--mediaServers.<name>.url=` | yes | Address of your Plex server, for example http://plex:32400. It stays exactly as typed; lootarr never replaces it with an address Plex advertises. |
| `mediaServers.<name>.token` | (secret, unset) | `LOOTARR_MEDIASERVERS_<NAME>_TOKEN` | `--mediaServers.<name>.token=` | yes | Plex authentication token. Paste one, or use Sign in with Plex when that flow is available. Give the value, ${env:NAME} or ${file:/path}. |
| `mediaServers.<name>.machineId` | — | `LOOTARR_MEDIASERVERS_<NAME>_MACHINEID` | `--mediaServers.<name>.machineId=` | yes | Machine identifier of the paired server. When set, tests fail if another server answers at this address. |
| `mediaServers.<name>.sectionMap.<name>` | — | `LOOTARR_MEDIASERVERS_<NAME>_SECTIONMAP_<NAME>` | `--mediaServers.<name>.sectionMap.<name>=` | yes | Maps path prefixes as lootarr sees them to the same folders as Plex sees them, for example /data/movies to /media/movies. Needed only when the two differ. |

### Notification plugins (`notifications`)

#### Built-in notifications (`type: native`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `notifications.<name>.urls.<n>` | (secret, unset) | `LOOTARR_NOTIFICATIONS_<NAME>_URLS_<N>` | `--notifications.<name>.urls.<n>=` | yes | One service URL per entry. URLs usually contain keys or tokens, so they are stored as secrets and shown masked. Give the value, ${env:NAME} or ${file:/path}. |

#### Notification services (shoutrrr) (`type: shoutrrr`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `notifications.<name>.urls.<n>` | (secret, unset) | `LOOTARR_NOTIFICATIONS_<NAME>_URLS_<N>` | `--notifications.<name>.urls.<n>=` | yes | One service URL per entry. URLs usually contain keys or tokens, so they are stored as secrets and shown masked. Give the value, ${env:NAME} or ${file:/path}. |

### Source plugins (`sources`)

#### MechanicalWavesCloud (`type: mechanicalwavescloud`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `sources.<name>.baseUrl` | — | `LOOTARR_SOURCES_<NAME>_BASEURL` | `--sources.<name>.baseUrl=` | yes | Address of the MechanicalWavesCloud source service lootarr searches and downloads through. |
| `sources.<name>.token` | (secret, unset) | `LOOTARR_SOURCES_<NAME>_TOKEN` | `--sources.<name>.token=` | yes | An access token of your MechanicalWavesCloud account; it unlocks liked and private uploads. Give the value, ${env:NAME} or ${file:/path}. |
| `sources.<name>.format` | `original` | `LOOTARR_SOURCES_<NAME>_FORMAT` | `--sources.<name>.format=` | yes | original keeps the uploaded file where the uploader allows it; mp3 takes the streaming copy. One of: original, mp3. |
| `sources.<name>.downloadDir` | — | `LOOTARR_SOURCES_<NAME>_DOWNLOADDIR` | `--sources.<name>.downloadDir=` | yes | Where fetched audio is written before import; on the same file system as the music library it is hardlinked. |

#### TrubadurCamp (`type: trubadurcamp`)

| Key | Default | Env | Flag | Live | Explanation |
|---|---|---|---|---|---|
| `sources.<name>.baseUrl` | — | `LOOTARR_SOURCES_<NAME>_BASEURL` | `--sources.<name>.baseUrl=` | yes | Address of the TrubadurCamp source service lootarr searches and downloads through. |
| `sources.<name>.identity` | (secret, unset) | `LOOTARR_SOURCES_<NAME>_IDENTITY` | `--sources.<name>.identity=` | yes | The session cookie of your TrubadurCamp account; it unlocks the albums in your collection. Give the value, ${env:NAME} or ${file:/path}. |
| `sources.<name>.format` | `flac` | `LOOTARR_SOURCES_<NAME>_FORMAT` | `--sources.<name>.format=` | yes | The format albums are downloaded in; FLAC keeps the original quality. One of: flac, mp3-320, mp3-v0, alac, aac-hi, vorbis, wav. |
| `sources.<name>.downloadDir` | — | `LOOTARR_SOURCES_<NAME>_DOWNLOADDIR` | `--sources.<name>.downloadDir=` | yes | Where fetched albums are written before import; on the same file system as the music library they are hardlinked. |
