// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Wire types of the lootarr /api/v1 surface the web UI reads (Go: internal/domain, internal/api,
// internal/{movies,queue,automation,importer,plugin}). Only the fields the screens use are typed.
import type { ManagedSource } from '../../lib/components/atoms/ManagedValue/ManagedValue.svelte';
import type { MediaKind } from '../../lib/tokens';
import type { Attention } from '../../lib/assign/model';

export interface ItemRef { kind: MediaKind; id: number }

export interface Movie {
  id: number;
  tmdbId: number;
  imdbId?: string;
  title: string;
  originalTitle?: string;
  year: number;
  runtimeMin?: number;
  inCinemas?: string;
  digital?: string;
  physical?: string;
  monitored: boolean;
  minAvailability: 'announced' | 'inCinemas' | 'released';
  profileKey: string;
  rootFolder: string;
  path: string;
  fileId?: number;
  addedAt: string;
  /** Cached artwork path (relative, like every API path); absent when the provider has none. */
  posterUrl?: string;
  fanartUrl?: string;
}

export interface MovieRecord {
  ids: Record<string, string>;
  title: string;
  originalTitle?: string;
  year: number;
  overview?: string;
  runtimeMin?: number;
  status?: string;
  inCinemas?: string;
  digital?: string;
  physical?: string;
  posterUrl?: string;
  genres?: string[];
}

export interface AddMovieRequest {
  tmdbId: number;
  rootFolder: string;
  profileKey: string;
  monitored: boolean;
  minAvailability: string;
  searchNow: boolean;
}

// ── TV ─────────────────────────────────────────────────────────────────

export type SeriesStatus = 'continuing' | 'ended' | 'upcoming' | '';
export type SeriesType = 'standard' | 'anime' | 'daily';
export type MonitorMode = 'all' | 'future' | 'missing' | 'existing' | 'firstSeason' | 'latestSeason' | 'pilot' | 'none';

export interface Series {
  id: number;
  tmdbId: number;
  tvdbId?: number;
  imdbId?: string;
  title: string;
  sortTitle?: string;
  year: number;
  status: SeriesStatus;
  network?: string;
  overview?: string;
  genres?: string[] | null;
  runtimeMin?: number;
  altTitles?: string[] | null;
  posterUrl?: string;
  fanartUrl?: string;
  rootFolder: string;
  path: string;
  profileKey: string;
  tags?: string[] | null;
  seriesType: SeriesType;
  seasonFolders: boolean;
  monitorNew: 'all' | 'none';
  monitored: boolean;
  addedAt: string;
}

export interface SeriesStats {
  seasonCount: number;
  /** Monitored episodes that have aired. */
  episodeCount: number;
  episodeFileCount: number;
  totalEpisodeCount: number;
  sizeOnDisk: number;
  nextAiring?: string | null;
  previousAiring?: string | null;
}

export interface SeriesSummary extends Series { stats: SeriesStats }

export interface SeriesRecord {
  ids: { tmdb: string; tvdb?: string; imdb?: string };
  title: string;
  year: number;
  network?: string;
  status?: SeriesStatus;
  overview?: string;
  posterUrl?: string;
  seasonCount?: number;
  genres?: string[] | null;
  runtimeMin?: number;
  /** 0 when the series is not in the library. */
  libraryId: number;
}

export interface Season {
  number: number;
  monitored: boolean;
  episodeCount: number;
  airedCount: number;
  monitoredCount: number;
  fileCount: number;
  sizeOnDisk: number;
}

export type EpisodeStatus = 'downloaded' | 'missing' | 'notAired' | 'unmonitored';

export interface Episode {
  id: number;
  seriesId: number;
  season: number;
  number: number;
  absolute?: number;
  title: string;
  airAt: string | null;
  runtimeMin?: number;
  monitored: boolean;
  fileId?: number;
  inMetadata: boolean;
  status: EpisodeStatus;
  file?: { path: string; size: number; quality: string; cutoffMet: boolean };
}

export interface SeriesDetail { series: SeriesSummary; seasons: Season[] | null; episodes: Episode[] | null }

export interface WantedEpisode extends CutoffFields {
  episode: Episode;
  series: { id: number; title: string; year: number; posterUrl?: string };
  reason: 'missing' | 'cutoff_unmet';
  available: boolean;
}

export interface QualityProfile { key: string; name: string; kinds?: MediaKind[]; default?: MediaKind[]; cutoff: string; upgrades: boolean; isDefault?: boolean }

export interface RootFolder {
  path: string; kind: MediaKind; accessible: boolean; freeSpace: number;
  writable?: boolean; problem?: '' | 'missing' | 'read-only' | 'full'; lastChecked?: string;
}

export type DownloadState =
  | 'queued' | 'downloading' | 'stalled' | 'completed' | 'import-pending' | 'importing' | 'import-blocked' | 'imported' | 'failed' | 'removed';

export interface Download {
  id: number;
  downloader: string;
  downloadId: string;
  protocol: string;
  kind: MediaKind;
  grabId: number;
  title: string;
  state: DownloadState;
  links: { item: ItemRef; status: string }[] | null;
  progress: number;
  size: number;
  downloaded: number;
  speed: number;
  eta: number;
  seeders: number;
  peers: number;
  category: string;
  held: boolean;
  statusReason?: string;
  /** Why lootarr will not process it on its own; absent when it will. */
  attention?: Attention;
  addedAt: string;
  /** Detail only (GET queue/{id}): the torrent record of a torrent download. */
  torrent?: QueueTorrent | null;
}

// ── torrent lifecycle ─────────────────────────────────────────────────────────

export type TorrentPhase =
  | 'downloading' | 'queued-download' | 'stalled' | 'no-metadata' | 'error' | 'missing-files' | 'seeding' | 'seed-queued' | 'stopped' | 'gone';
/** How the torrent's files compare with the library; '' until compared. */
export type TorrentVerdict = '' | 'in-library' | 'only-copy' | 'unknown' | 'checking';
export type TorrentMetadataState = 'none' | 'stored' | 'too-large' | 'unsupported';

/** How and when a torrent left its client. */
export interface TorrentRemoval { at: string; reason: string; cause: string; by: string; filesRemoved: number; filesKept: number }

/** The torrent of a queue download (GET queue/{id}). */
export interface QueueTorrent { id: number; magnetAvailable: boolean; private: boolean; removal?: TorrentRemoval | null }

/** An archived torrent (GET torrents): every torrent lootarr has seen in a client, newest seen first. */
export interface TorrentRecord {
  id: number;
  client: string;
  infoHash: string;
  name: string;
  size: number;
  category: string;
  private: boolean;
  trackers: string[] | null;
  phase: TorrentPhase;
  completedOn?: string | null;
  grabbed: boolean;
  downloadId?: number;
  firstSeen: string;
  lastSeen: string;
  inClient: boolean;
  metadata: TorrentMetadataState;
  verdict: TorrentVerdict;
  removal?: TorrentRemoval | null;
}

/** One record with its magnet and files (GET torrents/{id}). */
export interface TorrentDetail extends TorrentRecord {
  magnet: string;
  files?: { p: string; s: number }[] | null;
  download?: { id: number; state: DownloadState } | null;
}

export type CleanupGroupKey = 'imported-stopped' | 'given-up' | 'stuck-untracked' | 'finished-untracked';
export interface CleanupMember {
  torrentId: number; name: string; size: number; phase: TorrentPhase; verdict: TorrentVerdict;
  removable: boolean; delete: number; keep: number; why: string; waiting?: boolean;
}
export interface CleanupGroup {
  key: CleanupGroupKey; count: number; size: number; removable: number; removableSize: number; kept: number; members: CleanupMember[] | null;
}
/** GET torrents/cleanup: a client's torrents in four groups, with what a confirmation would remove. */
export interface CleanupView {
  client: string; checkedAt: string; checking: number; groups: CleanupGroup[] | null; excluded: { keepSeeding: number; held: number };
}
export type CleanupOutcomeKind = 'removed' | 'removed-kept-files' | 'kept' | 'failed';
export interface CleanupOutcome { torrentId: number; name?: string; outcome: CleanupOutcomeKind; why: string; filesRemoved: number; filesKept: number }
export interface CleanupResult { results: CleanupOutcome[] | null; removed: number; kept: number; failed: number }
/** Where the repeat report lists a torrent: removed at the next sync, waiting for its seeding, needing an item, or kept. */
export type RepeatGroup = 'remove' | 'waiting' | 'needs-assignment' | 'kept';
export interface RepeatEntry {
  torrentId: number; client: string; name: string; category: string; size: number; grabbed: boolean; phase: string;
  group: RepeatGroup; reason: string; items: string[]; filesDeleted: number; filesKept: number;
}
/** GET torrents/redundant: repeat downloads the library already holds, and what their removal would do; read only. */
export interface RepeatReport {
  clients: { client: string; automatic: boolean }[]; torrents: RepeatEntry[]; totals: Partial<Record<RepeatGroup, { count: number; size: number }>>;
}

export type TorrentOfferState = 'open' | 'accepted' | 'dismissed' | 'superseded';
/** A re-download lootarr offers for a library file that went missing. */
export interface TorrentOffer { id: number; torrentId: number; name: string; item: ItemRef; path: string; offeredAt: string; state: TorrentOfferState }
/** A re-added torrent: the grab and the download it started. */
export interface Readd { grabId: number; downloadId: number }

/** A download client's torrent lifecycle: support, the effective settings and the last sync. */
export interface DownloaderLifecycle {
  supported: boolean;
  autoRemove: boolean;
  keepSeeding: string[] | null;
  /** As configured: "client", "off" or a duration ("48h"). */
  seedQueueLimit: string;
  /** Resolved, in seconds; 0 = a torrent waiting to seed is never treated as finished. */
  effectiveSeedQueueLimit: number;
  lastSync?: string | null;
  lastError?: string;
  archived: number;
  backfilled: boolean;
}
/** GET downloaders: the configured download clients. */
export interface DownloaderView { key: string; name: string; type: string; protocols: string[] | null; capabilities: string[] | null; lifecycle?: DownloaderLifecycle | null }

/** One download's place in its client queue (GET /queue/order). */
export interface QueueOrderItem { id: number; position: number; downplayed?: boolean }
/** Whether a client keeps a queue lootarr can reorder; reason is 'unreachable' or 'no queue' when not. */
export interface QueueOrderClient { downloader: string; queue: boolean; reason?: string }
export interface QueueOrder { items: QueueOrderItem[]; clients: QueueOrderClient[] }

/** A download moved by "Downplay the stalled", as it was before the move. */
export interface DownplayMoved { id: number; title: string; speed: number; position: number }
export interface DownplayClient { downloader: string; downplayed: DownplayMoved[]; promoted: DownplayMoved[]; skipped?: string }
export interface DownplayResult { dryRun: boolean; thresholdKiB: number; downplayed: number; promoted: number; clients: DownplayClient[] }

export type ReasonCategory = 'safety' | 'permanent' | 'preference' | 'temporary';
export interface Reason { ruleId: string; category: ReasonCategory; message: string; summary?: string }

export interface Release {
  id: string;
  title: string;
  protocol: 'torrent' | 'usenet' | 'source';
  size: number;
  publishedAt: string;
  indexers: { key: string; name: string }[] | null;
  infoHash?: string;
  guid?: string;
  seeders: number;
  peers: number;
  grabs?: number;
  /** The indexer sent seeders or peers (absent: zero may mean "not reported"). */
  swarmReported?: boolean;
  files?: number;
  minimumRatio?: number;
}

export type Position = 'above' | 'on_target' | 'below';

/** How close a release is to the profile's target; absent when its quality is outside the profile. */
export interface Desirability {
  score: number;
  position: Position;
  qualitySteps: number;
  cutoff: string;
  sizeDelta?: number;
  preferredSize?: number;
  formatShortfall?: number;
  formatTarget?: number;
}

export type SwarmHealth = 'unknown' | 'none' | 'few' | 'some' | 'good';
export interface Swarm { seeders: number; leechers?: number; reported: boolean; health: SwarmHealth }

export type AvailabilityStatus = 'complete' | 'may_be_incomplete' | 'no_peers' | 'unknown';
export interface Availability { status: AvailabilityStatus; grabs?: number; files?: number; minimumRatio?: number }

export type OutcomeStatus = 'grab' | 'shadow' | 'outranked' | 'declined';
export interface Outcome { status: OutcomeStatus; lostTo?: { criterion: string; message: string } }
/** What automatic search would do with a result set. */
export interface AutomationVerdict { mode: 'active' | 'shadow'; pick?: string; outcomes: Record<string, Outcome> }

export interface Decision {
  releaseId: string;
  accepted: boolean;
  reasons: Reason[] | null;
  quality: string;
  resolution: number;
  formatScore: number;
  rankKey: string;
  override: 'allowed' | 'confirm' | 'never';
  desirability?: Desirability;
}

export interface Decided { release: Release; decision: Decision; swarm?: Swarm; availability?: Availability }

/** One line of GET /movies/{id}/releases (NDJSON). */
/** One indexer's state in a search: queued for a rate-limit slot (until), or a final answer. */
export interface SourceLineBody {
  source: string;
  state: 'queued' | 'ok' | 'failed' | 'timeout' | 'skipped';
  count: number;
  ms: number;
  until?: string;
  message?: string;
  final?: boolean;
  /** The answer came from results stored at this time; the indexer was not asked. */
  cachedAt?: string;
}

export type ReleaseLine =
  | { record: Decided }
  | { error: { source: string; message: string } }
  | { source: SourceLineBody }
  | { summary: { done: true; count: number; errors: number; releases: number; accepted: number;
      automation?: AutomationVerdict | null; rejections?: ReasonCount[] | null } & IndexerCounts };

/** How many indexers a search asked and how many ended without an answer, each state apart. */
export interface IndexerCounts { indexers: number; failed: number; timedOut?: number; queued?: number; skipped?: number }

export interface SearchSummary extends IndexerCounts { searches?: number; inQueue?: number; releases: number; accepted: number; grabbed?: string; shadowed?: string }

export interface ReasonCount { ruleId: string; category: string; message: string; count: number }

export interface SearchState {
  lastSearched?: string;
  nextEligible?: string;
  misses: number;
  lastResult?: { indexers: number; failed: number; releases: number; accepted: number; grabbed?: string; rejections?: ReasonCount[] };
}

export interface WantedEntry extends CutoffFields { movie: Movie; reason: string; available: boolean }

export interface BlocklistEntry {
  id: number;
  item: ItemRef;
  release: { indexer?: string; guid?: string; infoHash?: string; title: string };
  source: string;
  reason: string;
  addedAt: string;
}

export interface LiveEvent {
  eventId: string;
  type: string;
  occurredAt: string;
  actor: string;
  mediaKind?: MediaKind;
  items?: { ref: ItemRef & { variant?: string }; title: string; series?: string }[];
  data?: Record<string, unknown>;
}

export interface HistoryEntry { id: number; event: LiveEvent }

export type HealthStatus = 'ok' | 'degraded' | 'backed_off' | 'failing' | 'action_needed' | 'disabled';
export interface IntegrationHealth {
  ref: { type: string; key: string };
  status: HealthStatus;
  since: string;
  lastOkAt?: string;
  lastErrorClass?: string;
  lastErrorMessage?: string;
  consecutiveFailures: number;
  nextRetryAt?: string;
  fixHint?: string;
}

/** One window's learned rate limit and how it was found. */
export interface RateCeiling {
  windowSeconds: number;
  limit: number;
  source: 'advertised' | 'declared' | 'throttle' | 'probe';
  foundAt: string;
}

/** What the outbound client learned about one service's rate limit. */
export interface RateLimitStatus {
  service: string;
  ceilings: RateCeiling[];
  recent: { windowSeconds: number; count: number }[];
  /** Requests per second allowed now; 0 = not paced. */
  pace: number;
  probe: 'normal' | 'gentle' | 'off';
  probing: boolean;
  lastThrottle?: string;
  checkedAt?: string;
  nextCheck?: string;
  heldUntil?: string;
}

export interface RateLimits {
  enabled: boolean;
  items: RateLimitStatus[] | null;
}

export interface JobState {
  name: string;
  enabled: boolean;
  heavy: boolean;
  running: boolean;
  lastStart?: string;
  lastFinish?: string;
  lastResult: '' | 'ok' | 'failed';
  lastError?: string;
  failures: number;
  nextRun?: string;
  intervalSeconds: number;
}

export interface BuildInfo {
  version: string;
  commit: string;
  tag: string;
  goVersion: string;
  buildDate: string;
  dirty: boolean;
}

export interface SystemStatus {
  version: string;
  uptimeSeconds: number;
  configSource: { kind: 'file' | 'args' | 'env' | 'defaults' | string; path?: string; ignored?: string[] };
  enabledKinds: MediaKind[];
  pluginCount: number;
  build?: BuildInfo;
}

export interface PluginField {
  key: string;
  type: 'text' | 'secret' | 'number' | 'bool' | 'enum' | 'multiselect' | 'duration' | 'size' | 'url' | 'path' | 'regex' | 'list' | 'map';
  label: string;
  help?: string;
  required?: boolean;
  default?: unknown;
  options?: string[];
  showIf?: string;
  min?: number;
  max?: number;
  secret?: boolean;
}

export interface PluginManifest {
  id: string;
  kind: string;
  version: string;
  apiVersion: number;
  name: string;
  delivery: string;
  capabilities?: string[];
  settings: PluginField[];
}

/** An indexer from the config file or the web UI (secret values never included). */
export interface IndexerRow {
  key: string;
  name: string;
  plugin: string;
  pluginName: string;
  delivery: string;
  source: 'config' | 'ui';
  /** The config key and source that set a config indexer. */
  managedBy?: ManagedSource;
  enabled: boolean;
  running: boolean;
  priority: number;
  settings: Record<string, unknown>;
  secretsSet: string[];
  health?: IntegrationHealth;
  torznab: string;
}

/** A tracker definition file: bundled or the owner's, valid or with its problems. */
export interface DefinitionEntry {
  id: string;
  name: string;
  description?: string;
  language?: string;
  privacy?: 'public' | 'semi-private' | 'private';
  version?: string;
  origin: 'bundled' | 'user';
  file: string;
  overrides?: boolean;
  valid: boolean;
  problems?: { path: string; line: number; message: string }[];
  login?: string;
  modes?: string[];
}

/** What a connection test found. */
export interface IndexerTest {
  ok: boolean;
  class?: string;
  message: string;
  caps?: { modes: string[] | null; idParams: string[] | null; categories: Record<string, string> | null; limit: number };
  elapsedMs: number;
  /** Accepted settings that are likely to cause trouble. */
  warnings?: string[];
}

/** A create or edit request; omitted fields keep their value on edit. */
export interface IndexerInput {
  key?: string;
  plugin?: string;
  name?: string;
  enabled?: boolean;
  settings?: Record<string, unknown>;
}

export interface TorznabState {
  enabled: boolean;
  all: string;
}

// ── music ──────────────────────────────────────────────────────────────────
export type AlbumType = 'album' | 'ep' | 'single' | 'broadcast' | 'other';
export type AlbumMonitor = 'all' | 'missing' | 'existing' | 'future' | 'first' | 'latest' | 'none';
export type MonitorNewItems = 'all' | 'new' | 'none';
export type AlbumStatus = 'downloaded' | 'partial' | 'missing' | 'notReleased' | 'unmonitored';

export interface Artist {
  id: number;
  mbid: string;
  name: string;
  sortName: string;
  disambiguation?: string;
  type?: string;
  country?: string;
  rootFolder: string;
  path: string;
  profileKey: string;
  metadataProfile: string;
  monitorNew: MonitorNewItems;
  monitored: boolean;
  tags: string[];
  addedAt: string;
}

export interface ArtistStats {
  albumCount: number;
  totalAlbums: number;
  monitoredAlbums: number;
  albumsWithFiles: number;
  trackFileCount: number;
  sizeOnDisk: number;
  nextRelease: string | null;
  lastRelease: string | null;
}

export interface ArtistSummary extends Artist { stats: ArtistStats; coverUrl?: string }

export interface ArtistRecord {
  mbid: string;
  name: string;
  sortName: string;
  disambiguation?: string;
  type?: string;
  country?: string;
  beginYear?: number;
  libraryId: number;
}

export interface Album {
  id: number;
  artistId: number;
  mbid: string;
  title: string;
  primaryType: AlbumType;
  secondaryTypes: string[] | null;
  releaseDate: string | null;
  monitored: boolean;
  pinReason?: '' | 'owner' | 'list' | 'import';
  editionMbid?: string;
  editionLocked: boolean;
  mediumCount: number;
  trackCount: number;
  durationSec: number;
}

export interface AlbumView extends Album {
  status: AlbumStatus;
  inProfile: boolean;
  fileCount: number;
  sizeOnDisk: number;
  quality?: string;
  cutoffMet: boolean;
  coverUrl?: string;
}

export interface ArtistDetail { artist: ArtistSummary; albums: AlbumView[] | null }

export interface Track {
  id: number;
  albumId: number;
  recordingMbid?: string;
  medium: number;
  mediumFormat?: string;
  number: number;
  title: string;
  durationSec: number;
  fileId?: number;
  file?: { path: string; size: number; quality: string };
}

export interface AlbumDetail { album: AlbumView; artist: { id: number; name: string }; tracks: Track[] | null }

export interface MusicProfileOption { key: string; name: string }
export interface MusicProfiles { quality: (MusicProfileOption & { cutoff: string; isDefault: boolean })[]; metadata: MusicProfileOption[] }

// ── plugin modules and the catalogue ────────────────────────────────────────

export type {
  ActionOutcome, ActionResult, InstanceRef, ModuleAction, ModuleField, ModuleFieldType, ModuleGroup, ModulePattern,
  ModulePermissions, ModuleSchema, ModuleTextRule, PermissionDiff, Problem,
} from '../../lib/forms/plugin-types';
import type { InstanceRef, ModulePermissions, ModuleSchema, PermissionDiff, Problem } from '../../lib/forms/plugin-types';

export interface ModuleManifest {
  id: string;
  name: string;
  version: string;
  kind: string;
  abiVersion: number;
  description?: string;
  author?: string;
  license?: string;
  homepage?: string;
  permissions: ModulePermissions;
  limits: { memoryMiB?: number; callTimeoutMs?: number; concurrency?: number };
  settings: ModuleSchema;
}


export type ModuleStatus = 'active' | 'failed' | 'unloaded' | 'uninstalled';

export interface ModuleInfo {
  id: string;
  version: string;
  previous?: string;
  sha256: string;
  kind: string;
  status: ModuleStatus;
  error?: string;
  /** Running module instances. */
  instances: number;
  ops?: string[];
  manifest: ModuleManifest;
  usedBy: InstanceRef[] | null;
  source: 'catalogue' | 'file';
  /** Config section that holds instances of this module's kind. */
  configSection?: string;
}

export interface PluginPolicy {
  uiInstall: boolean;
  autoUpdate: 'off' | 'patch' | 'minor';
  catalogueUrl: string;
  lockKey: 'plugins.uiInstall' | string;
}

export interface ModuleList { items: ModuleInfo[] | null; policy: PluginPolicy }

export interface CatalogueEntry {
  id: string;
  name: string;
  version: string;
  kind: string;
  abiVersion: number;
  description?: string;
  author?: string;
  license?: string;
  homepage?: string;
  permissions: ModulePermissions;
  minLootarr?: string;
  size: number;
  sha256: string;
  url: string;
  attestation?: unknown;
}


export type OfferState = 'available' | 'installed' | 'update' | 'update_needs_approval' | 'older' | 'incompatible';

export interface CatalogueOffer {
  entry: CatalogueEntry;
  state: OfferState;
  /** "needs lootarr ≥ 1.5.0" */
  reason?: string;
  installed?: string;
  diff?: PermissionDiff;
}

export interface CatalogueView {
  source: { url: string; release?: string; generated?: string; fetchedAt?: string; stale: boolean; error?: string };
  offers: CatalogueOffer[] | null;
  policy: PluginPolicy;
}

export interface ActionRequest { instance?: string; values: Record<string, unknown> }

export interface ProblemList { problems: Problem[] | null }

/** DELETE answer: the configured instances that now report "module not installed". */
export interface UninstallResult { usedBy?: InstanceRef[] | null; instances?: InstanceRef[] | null }

// ── custom formats and quality profiles ─────────────────────────────────────

export type ConditionKind =
  | 'title' | 'group' | 'edition' | 'source' | 'resolution' | 'modifier' | 'codec' | 'audio' | 'channels' | 'hdr'
  | 'language' | 'flag' | 'size' | 'releasetype' | 'year' | 'container' | 'bitdepth' | 'dvfallback';

export interface ConditionDoc {
  kind: ConditionKind; pattern?: string; values?: string[]; min?: number; max?: number;
  negate?: boolean; required?: boolean; except?: boolean;
}
export interface FormatDoc { key: string; name: string; conditions: ConditionDoc[] }

export interface ManagedRef { key: string; kind: string; file?: string; name?: string }

/** The plugin module maintaining a format or profile. */
export interface PluginOrigin { module: string; name: string; localKey: string }
export interface FormatRow extends FormatDoc { origin: 'database' | 'config' | 'plugin'; managed?: ManagedRef; plugin?: PluginOrigin; usedBy: string[] }

export interface GroupDoc { name?: string; qualities: string[] }
export interface ScoreDoc { format: string; score: number; reject?: boolean }
export interface SizeDoc { quality: string; min: number; preferred?: number; max: number }
export interface ProfileDoc {
  key: string; name: string; kinds: MediaKind[]; groups: GroupDoc[]; cutoff: string; upgrades: boolean;
  formats?: ScoreDoc[]; minFormatScore: number; cutoffFormatScore: number; minUpgradeFormatScore?: number;
  sizes?: SizeDoc[]; allowDiscImage?: boolean; allow3D?: boolean;
}
export interface ProfileRow extends ProfileDoc {
  builtin: boolean; origin: 'builtin' | 'database' | 'config' | 'plugin'; managed?: ManagedRef; plugin?: PluginOrigin; items: number;
  default?: MediaKind[];
}

export interface ConditionKindInfo {
  kind: ConditionKind; label: string; input: 'pattern' | 'values' | 'range'; unit?: string;
  values?: { value: string; label: string }[]; open?: boolean;
}
export interface QualityChoice { id: string; name: string; belowFloor?: boolean }
export interface QualityChoices { conditionKinds: ConditionKindInfo[]; qualities: Partial<Record<MediaKind, QualityChoice[]>> }

export interface FormatTestResult {
  title: string;
  parsed: Record<string, unknown>;
  formats: { key: string; name: string; matched: boolean; conditions: boolean[] }[];
}

/** One run of the artwork cache's shrinking (counts and bytes freed). */
export interface CacheRun { at: string; reencoded: number; resized: number; evicted: number; metadataEvicted: number; bytesFreed: number }

/** GET system/cache: the artwork cache's usage. */
export interface CacheStatus {
  enabled: boolean;
  dir: string;
  maxSize: number;
  usage: number;
  imageBytes: number;
  metadataBytes: number;
  images: number;
  variants: number;
  misses: number;
  requests: number;
  hits: number;
  hitRate: number;
  highWater: number;
  lowWater: number;
  lastRun?: CacheRun;
}

// ── profile providers ────────────────────────────────────────────────────────

export interface OnboardingStep { title: string; description?: string; fields: string[] }
export interface Onboarding { title: string; description?: string; steps: OnboardingStep[] }
export interface ProviderDescribe { dataVersion?: string; onboarding?: Onboarding }
export interface ProviderWarning { code: string; text: string }
export interface ProviderSection { title: string; lines: string[] }
export type ProviderAction = 'create' | 'update' | 'unchanged' | 'retire' | 'retireKeep' | 'detached' | 'config';
export interface ProviderChange { path: string; before: unknown; after: unknown }
export interface ProviderEntry {
  type: 'format' | 'profile'; key: string; localKey: string; name: string; action: ProviderAction; changes?: ProviderChange[]; usedBy: number;
}
export interface AdoptionCandidate {
  declaredKey: string; name: string; targetKey: string; targetName: string; type: 'format' | 'profile'; match: 'sameContent' | 'sameName'; usedBy: number;
}
export interface ProviderPlan { planId: string; entries: ProviderEntry[]; adoption?: AdoptionCandidate[] }
export interface ProviderPreview {
  planId: string; plan: ProviderPlan; summary: string[]; warnings: ProviderWarning[]; explain: ProviderSection[]; dataVersion?: string;
}
export type ProviderState = 'ok' | 'changesWaiting' | 'error';
export interface ProviderView {
  id: string; name: string; version: string; active: boolean; dataVersion?: string; settingsOrigin: 'db' | 'config'; managed?: ManagedRef;
  state: ProviderState; error?: string; waiting: number; formats: number; profiles: number;
}
export interface ProviderDetail extends ProviderView {
  settings: Record<string, unknown>; applyUpdates: 'ask' | 'auto'; schema: import('../../lib/forms/plugin-types').ModuleSchema;
  pending?: ProviderPlan; detached: string[]; reattachable: string[]; appliedAt?: string;
}
export interface ProviderOfferInstalled { id: string; name: string; onboarding: Onboarding; schema: import('../../lib/forms/plugin-types').ModuleSchema }
export interface ProviderOfferCatalogue {
  id: string; name: string; description?: string; version: string; permissions: import('../../lib/forms/plugin-types').ModulePermissions;
}
export interface ProviderOffer { show: boolean; showOnEmpty: boolean; installed: ProviderOfferInstalled[]; catalogue: ProviderOfferCatalogue[] }
export interface DefaultProfiles { tv: string; movie: string; managed?: ManagedRef }

// ── federation (System › Federation) ────────────────────────────────────────

/** Why a peer is paused; empty while it syncs. */
export type FederationPause = '' | 'mode_mismatch' | 'version' | 'identity';
export interface FederationNode { id: string; name: string; mode: string; protocol: string }
export interface FederationPeer {
  id: string;
  name: string;
  url: string;
  /** Media kinds shared with this peer. */
  kinds: string[];
  status: 'idle' | 'syncing' | 'backing_off' | 'paused' | 'forgotten';
  health: HealthStatus;
  lastSyncAt?: string;
  /** Changes the peer has that this node has not applied yet. */
  lag: number;
  mode: string;
  protocol: string;
  paused: FederationPause;
  forgotten: boolean;
  /** When this node takes files from the peer. */
  fallback: FederationFallback;
}
/** off | automatic | manual for each trigger; downloadLimit in bytes/s, 0 = no limit. */
export interface FederationFallback { stalled: string; notFound: string; held?: string; afterMisses: number; downloadLimit: number; window: string }
export interface FederationStatus {
  enabled: boolean;
  node: FederationNode;
  peers: FederationPeer[];
  /** Changes waiting to be sent or applied. */
  pending: number;
  /** Peers whose lag keeps old changes from being compacted away. */
  compactionHeldBy: string[];
}
export interface FederationChange {
  at: string;
  origin: string;
  originName: string;
  kind: string;
  itemKey: string;
  title: string;
  op: string;
  applied: boolean;
}
export interface FederationChanges { items: FederationChange[]; next?: string }
export type FederationTransferState = 'queued' | 'downloading' | 'stalled' | 'completed' | 'failed';
export interface FederationTransfer {
  downloadId: number;
  itemKey: string;
  title: string;
  peer: string;
  state: FederationTransferState;
  size: number;
  done: number;
  /** Bytes per second. */
  rate: number;
  error?: string;
}
/** Progress of one peer's backfill of a kind, measured from its start time. */
export interface FederationExperiment {
  peer: string;
  kind: string;
  startedAt: string;
  itemsTotal: number;
  itemsDone: number;
  itemsRemaining: number;
  /** Units the peer lacks (or whose copy this node's profile refuses). */
  itemsMissing: number;
  itemsFailed: number;
  bytesTotal: number;
  /** Imported plus fetched so far by running transfers. */
  bytesDone: number;
  bytesRemaining: number;
  /** Some units were not asked for yet: their size is the average of the known ones. */
  estimated: boolean;
  /** Bytes per second since the start. */
  rate: number;
  /** Bytes per second over the last hour (imported units). */
  hourRate: number;
  eta?: string;
  finishedAt?: string;
}
export interface FederationOffer {
  itemKey: string;
  unit: string;
  title: string;
  peer: string;
  reason: string;
  quality?: string;
  createdAt: string;
}

// Library › Recycle area and Unmapped files.
export interface LibraryItem { ref: ItemRef & { variant?: string }; title: string; series?: string }
export type RecycleReason = 'upgrade-replaced' | 'item-deleted' | 'restore' | 'adopt';
export type FileAvailability = 'available' | 'unavailable' | 'gone';
export interface RecycledFile {
  id: number;
  originalPath: string;
  recyclePath: string;
  items: LibraryItem[] | null;
  kind: MediaKind;
  reason: RecycleReason;
  size: number;
  recycledAt: string;
  /** Null while the file is kept (purge off or in dry-run). */
  expiresAt: string | null;
  kept: boolean;
  availability: FileAvailability;
  restorable: boolean;
  /** A file sits at the original path: restoring moves it to the recycle area. */
  occupied: boolean;
}
export interface RecycleSummary { count: number; size: number; purgeMode: 'off' | 'dry-run' | 'live'; keepDays: number }
export interface RestoreResult { id: number; path: string; items: LibraryItem[] | null; relinked: boolean; replaced?: string; replacedAction?: number }
export type PurgeOutcome = 'purged' | 'already-gone' | 'unavailable' | 'kind-inactive' | 'not-found' | 'failed';
export interface PurgeResult { id: number; outcome: PurgeOutcome; size: number; message?: string }
/** '' is no suggestion; filters and badges call it 'none'. */
export type MatchConfidence = 'high' | 'medium' | 'low' | '';
export interface Suggestion { items: LibraryItem[]; label: string; confidence: MatchConfidence; reasons: string[] | null; hasFile: boolean }
export interface UnmappedEntry {
  id: number;
  root: string;
  kind: MediaKind;
  path: string;
  /** The file's folder relative to its root ('' at the top). */
  folder: string;
  size: number;
  modifiedAt: string;
  firstSeen: string;
  lastSeen: string;
  suggestions: Suggestion[] | null;
  ignored: boolean;
  available: boolean;
}
export interface UnmappedSummary {
  count: number;
  ignored: number;
  byConfidence: Record<'high' | 'medium' | 'low' | 'none', number>;
  lastScan: { at: string; tookMs: number; result: string } | null;
  scanning: boolean;
  roots: { path: string; kind: MediaKind; available: boolean; count: number }[];
}
export type AdoptOutcome = 'adopted' | 'would-adopt' | 'occupied' | 'state-changed' | 'no-suggestion' | 'kind-inactive' | 'failed';
export interface AdoptResult { id: number; outcome: AdoptOutcome; items?: LibraryItem[]; current?: string[]; replaced?: string[]; message?: string }
export interface IgnoreResult { id: number; ignored: boolean }

// Wanted › Cutoff unmet and Calendar.
/** What an item below its cutoff has and works towards (quality ids). */
export interface UpgradeGap { currentQuality: string; currentScore: number; cutoffQuality: string; cutoffScore: number }
/** Fields the wanted lists add to each row: the last search and, below cutoff, the upgrade gap. */
export interface CutoffFields { search?: SearchState; upgrade?: UpgradeGap }
export interface WantedAlbum extends CutoffFields { album: Album; artist: { id: number; name: string }; reason: string; files: number }
export type WantedKind = 'movie' | 'tv' | 'music';
export interface WantedSummary {
  backlog: { perRun: number; intervalSeconds: number };
  kinds: { kind: WantedKind; mode: 'active' | 'shadow'; missing: number; cutoffUnmet: number }[];
}
export type CalendarStatus = 'has_file' | 'queued' | 'not_available' | 'wanted';
export interface CalendarEntry {
  id: string;
  kind: 'tv' | 'movie';
  item: ItemRef;
  parent?: { id: number; title: string };
  title: string;
  /** "S02E05 · Title" for episodes; empty for movies. */
  detail: string;
  at: string;
  /** Movie release dates: a date, not a time of day. */
  allDay: boolean;
  dateType: 'airs' | 'inCinemas' | 'digital' | 'physical';
  status: CalendarStatus;
  runtimeMin?: number;
}

// ── backups ──────────────────────────────────────────────────────────────────
export type BackupKind = 'scheduled' | 'manual' | 'pre-restore' | 'pre-migration';
export interface BackupArchive {
  name: string;
  kind: BackupKind;
  createdAt: string;
  sizeBytes: number;
  lootarrVersion?: string;
  schemaVersion?: number;
  restorable: boolean;
  pendingRestore: boolean;
}
export interface BackupSchedule {
  enabled: boolean;
  intervalSeconds: number;
  keep: number;
  nextRun?: string;
  intervalKey: string;
  keepKey: string;
  /** Where the settings come from: file, args or env. */
  source: string;
}
export type RestoreState = 'pending' | 'applying' | 'done' | 'failed';
export interface RestoreRecord {
  state: RestoreState;
  archive: string;
  requestedAt: string;
  requestedBy: string;
  finishedAt?: string;
  beforeArchive?: string;
  fromVersion?: string;
  schemaVersion?: number;
  error?: string;
}
export interface CommandState {
  id: string;
  name: string;
  state: 'running' | 'completed' | 'failed';
  progress: number;
  message?: string;
  startedAt: string;
  finishedAt?: string;
  result?: { file?: string; sizeBytes?: number };
}
export interface BackupList {
  schedule: BackupSchedule;
  freeBytes: number;
  command?: CommandState;
  restore?: RestoreRecord;
  archives: BackupArchive[];
}

/** A section of plugin instances that Settings lists and edits. */
export type IntegrationSection = 'downloadClients' | 'notifications' | 'mediaServers' | 'metadata' | 'chatbots';

/** A download client, notification, media server, metadata provider or chat bot from the config file or the web UI (secret values never included). */
export interface IntegrationRow {
  section: IntegrationSection;
  key: string;
  name: string;
  plugin: string;
  pluginName: string;
  kind: string;
  source: 'config' | 'ui';
  /** The config key and source that set a config row. */
  managedBy?: ManagedSource;
  /** A copy saved in the web UI waits behind the config entry and comes back when the entry is removed. */
  shadowed?: boolean;
  editable: boolean;
  enabled: boolean;
  running: boolean;
  settings: Record<string, unknown>;
  secretsSet: string[];
  health?: IntegrationHealth;
  /** A stored entry that no longer loads, with the reason. */
  problem?: string;
}

/** A create or edit request; omitted fields keep their value, an empty secret keeps the stored one. */
export interface IntegrationInput {
  key?: string;
  plugin?: string;
  name?: string;
  enabled?: boolean;
  settings?: Record<string, unknown>;
  /** Keep the change although its connection test failed. */
  saveAnyway?: boolean;
}

/** What a connection test found. */
export interface IntegrationTest {
  ok: boolean;
  class?: string;
  message: string;
  elapsedMs: number;
  warnings?: string[];
}

/** A download client's live state, as GET /downloaders adds it to the client. */
export interface DownloaderView {
  health?: IntegrationHealth;
  stats?: {
    downSpeed: number; upSpeed: number; freeSpace: number; paused: boolean; altSpeed: boolean;
    limits: { downKiB: number; upKiB: number };
    /** The client's application version, when it reports one. */
    version?: string;
  };
  statsError?: string;
}

/** One config apply outcome as History holds it. */
export interface ConfigApplyDetail {
  reason: 'start' | 'file-changed' | 'invalid' | 'missing' | string;
  source: string;
  path?: string;
  live?: string[];
  bootstrap?: string[];
  error?: string;
}

/** Where the configuration comes from and how it was last applied. */
export interface ConfigStatus {
  source: { kind: 'file' | 'args' | 'env' | 'defaults' | string; path?: string; ignored?: string[] };
  warnings: string[];
  lastApply?: { at: string; outcome: 'applied' | 'failed'; eventId: string; detail: ConfigApplyDetail };
}

/** One sample title as each naming template renders it. */
export interface NamingExample { sample: string; folder: string; sub?: string; file: string }

/** The effective naming of one media kind. */
export interface KindNaming {
  kind: MediaKind;
  rename: boolean;
  colon: string;
  colonManagedBy?: ManagedSource;
  templates: { field: string; label: string; doc: string; template: string; managedBy?: ManagedSource }[];
  examples: NamingExample[];
}

/** Naming of every shown kind and how imports treat files. */
export interface NamingView {
  kinds: KindNaming[];
  import: {
    placement: string;
    samples: string;
    extras: string[];
    recycleDays: number;
    recycleRules: Record<string, string>;
    managedBy: Record<string, ManagedSource>;
  };
}

// Books: authors, works, and one wanted unit per work and format (ebook, audiobook).
export type BookFormat = 'ebook' | 'audiobook';
export type BookUnitStatus = 'missing' | 'have' | 'cutoff_unmet' | 'unreleased' | 'not_wanted';
export type BookNewWorks = 'all' | 'new' | 'none';
export interface BookAuthor {
  id: number; olId: string; name: string; sortName: string; rootFolder: string; path: string;
  ebookProfile: string; audiobookProfile: string; metadataProfile: string; newWorks: BookNewWorks;
  monitored: boolean; tags: string[]; addedAt: string; refreshedAt: string; nextRefresh: string;
}
export interface BookFormatCount { wanted: number; have: number }
export interface BookAuthorRow extends BookAuthor { ebook: BookFormatCount; audiobook: BookFormatCount; sizeBytes: number; coverUrl?: string }
export interface BookWork {
  id: number; authorId: number; olId: string; local: boolean; title: string; sortTitle: string; firstYear: number;
  publishDate: string | null; series: string; seriesPosition: string; collection: boolean; languages: string[] | null;
  pages: number; coverId: string; otherAuthors: string[] | null; aliasOf?: number; editionsFetchedAt: string;
}
export interface BookFileView { fileId: number; path: string; size: number; quality: string; part: number }
export interface BookUnitView {
  unitId: number; format: BookFormat; wanted: boolean; monitored: boolean; status: BookUnitStatus;
  quality?: string; sizeBytes?: number; parts?: number; files?: BookFileView[];
}
export interface BookWorkRow extends BookWork { coverUrl?: string; units: Partial<Record<BookFormat, BookUnitView>> }
export interface BookSeries { name: string; workIds: number[] }
export interface BookAuthorDetail { author: BookAuthor; works: BookWorkRow[]; series: BookSeries[] }
export interface BookEdition {
  id: number; workId: number; olId: string; local: boolean; isbn10?: string; isbn13?: string; asin?: string; format: BookFormat | '';
  language?: string; publisher?: string; publishDate?: string; pages?: number; durationSec?: number; narrator?: string;
}
export interface BookWorkDetail { work: BookWork; author: BookAuthor; coverUrl?: string; editions: BookEdition[]; units: BookUnitView[]; stale: boolean }
export interface BookAuthorHit { id: string; name: string; sortName?: string; birthYear?: number; deathYear?: number; workCount?: number; topWork?: string; libraryId: number }
export interface BookEditionHit { id: string; workId: string; title?: string; isbn13?: string[]; format?: string; publishers?: string[]; published?: string }
export interface BookWorkHit {
  id: string; title: string; subtitle?: string; authorIds?: string[]; authorNames?: string[]; firstYear?: number; series?: string;
  libraryId: number; authorName: string; coverUrl?: string; edition?: BookEditionHit;
}
export interface BookLookup { authors: BookAuthorHit[]; works: BookWorkHit[] }
export interface BookProfileChoice { key: string; name: string; cutoff: string; isDefault: boolean }
export interface BookMetadataProfile { key: string; name: string; minPages: number; languages: string[] | null; excludeCollections: boolean; builtin: boolean }
export interface BookMetadataProfileView extends BookMetadataProfile { inUse: number }
export interface BookProfiles { ebook: BookProfileChoice[]; audiobook: BookProfileChoice[]; metadata: BookMetadataProfile[]; defaults: Record<string, string> }
export interface BookCandidate { editionId: number; score: number; evidence: string }
export interface BookPayloadFile { rel: string; size: number; part: number }
export interface BookPendingImport {
  downloadId: number; unit: { id: number; workId: number; format: BookFormat }; work: BookWork; author: BookAuthor;
  reason: 'low-confidence' | 'different-book' | 'no-files' | 'owner'; candidates: BookCandidate[]; files: BookPayloadFile[];
}
export interface BookRename { fileId: number; from: string; to: string }
export interface BookImportOutcome {
  downloadId: number; status: 'imported' | 'partial' | 'blocked' | 'failed'; reasonCode?: string;
  items: { outcome: string; newPaths?: string[]; quality?: string; reason?: string }[] | null;
}
