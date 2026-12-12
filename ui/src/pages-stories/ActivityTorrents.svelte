<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): Activity › Torrents, the real screen over a fixture API. -->
<script lang="ts" module>
  import type { CleanupMember, CleanupView, DownloaderView, TorrentOffer, TorrentRecord } from '../app/api/types';
  import { NOW } from '../lib/storybook/fixtures';

  const ago = (min: number) => new Date(NOW - min * 60_000).toISOString();
  const lifecycle = { supported: true, autoRemove: true, keepSeeding: ['lan', 'lootarr-share'], seedQueueLimit: 'client', effectiveSeedQueueLimit: 172800, archived: 688, backfilled: true };
  const clients: DownloaderView[] = [
    { key: 'qbittorrent', name: 'qbittorrent', type: 'qbittorrent', protocols: ['torrent'], capabilities: [], lifecycle },
    { key: 'sabnzbd', name: 'SABnzbd', type: 'sabnzbd', protocols: ['usenet'], capabilities: [], lifecycle: null },
  ];
  const member = (torrentId: number, name: string, size: number, o: Partial<CleanupMember> = {}): CleanupMember => ({
    torrentId, name, size, phase: 'stopped', verdict: 'in-library', removable: true, delete: 1, keep: 2, why: '', ...o,
  });
  const cleanup: CleanupView = {
    client: 'qbittorrent', checkedAt: ago(6), checking: 12, excluded: { keepSeeding: 4, held: 1 },
    groups: [
      { key: 'imported-stopped', count: 540, size: 1.9e12, removable: 538, removableSize: 1.88e12, kept: 2, members: [
        member(1, 'The.Long.Haul.S02.1080p.WEB-DL', 41e9), member(2, 'Harbour.Lights.2024.1080p', 6.2e9),
        member(3, 'Tidewater - Low Tide (2019) [FLAC]', 4.3e8, { removable: false, verdict: 'only-copy', why: 'only copy: the library does not hold these files', delete: 0, keep: 12 }),
      ] },
      { key: 'given-up', count: 23, size: 9.4e10, removable: 21, removableSize: 8.8e10, kept: 2, members: [] },
      { key: 'stuck-untracked', count: 7, size: 3.1e10, removable: 0, removableSize: 0, kept: 7, members: [] },
      { key: 'finished-untracked', count: 31, size: 2.4e11, removable: 12, removableSize: 6.2e10, kept: 19, members: [] },
    ],
  };
  const rec = (id: number, o: Partial<TorrentRecord>): TorrentRecord => ({
    id, client: 'qbittorrent', infoHash: id.toString(16).padStart(40, 'a'), name: 'Harbour.Lights.2024.1080p.WEB-DL', size: 6.2e9, category: 'movies', private: false,
    trackers: [], phase: 'seeding', grabbed: true, firstSeen: ago(60 * 24 * 20), lastSeen: ago(5), inClient: true, metadata: 'stored', verdict: 'in-library', ...o,
  });
  const archive: TorrentRecord[] = [
    rec(1, {}),
    rec(2, { name: 'The.Long.Haul.S02.1080p.WEB-DL', category: 'tv', size: 41e9, phase: 'stopped' }),
    rec(3, { name: 'Members.Only.Concert.2023.1080p.BluRay', private: true, verdict: '' }),
    rec(4, { name: 'Lighthouse.Keepers.2021.2160p', size: 18e9, phase: 'gone', inClient: false, lastSeen: ago(60 * 72),
      removal: { at: ago(60 * 72), reason: '', cause: 'imported_stopped', by: 'automation', filesRemoved: 1, filesKept: 2 } }),
    rec(5, { name: 'Linux.Distro.Collection', category: 'lan', grabbed: false, size: 9.8e9, verdict: 'only-copy' }),
  ];
  const offers: TorrentOffer[] = [
    { id: 1, torrentId: 4, name: 'Lighthouse.Keepers.2021.2160p', item: { kind: 'movie', id: 12 }, path: '/media/movies/Lighthouse Keepers (2021)/Lighthouse Keepers.mkv', offeredAt: ago(35), state: 'open' },
  ];

  /** Answers the screen's calls from the fixtures above. */
  const fixtureFetch = async (url: string) => {
    const path = url.replace(/^api\/v1\//, '').split('?')[0];
    const body = path === 'downloaders' ? { items: clients }
      : path === 'torrents/cleanup' ? cleanup
      : path === 'torrents/offers' ? offers
      : path === 'torrents' ? { items: archive }
      : /^torrents\/\d+$/.test(path) ? { ...archive[0], magnet: `magnet:?xt=urn:btih:${archive[0].infoHash}&dn=Harbour.Lights.2024` }
      : {};
    return new Response(JSON.stringify(body), { status: 200 });
  };
</script>

<script lang="ts">
  import Shell from './Shell.svelte';
  import Torrents from '../app/screens/activity/Torrents.svelte';
  import { Client } from '../app/api/client';
  import { setApp, type AppContext } from '../app/context.svelte';
  import { ToastQueue } from '../lib/toast/toasts.svelte';

  let { tab = 'cleanup' }: { tab?: string } = $props();
  // svelte-ignore state_referenced_locally
  history.replaceState(null, '', tab === 'cleanup' ? '#/activity/torrents' : `#/activity/torrents?tab=${tab}`);
  const toasts = new ToastQueue();
  setApp({
    api: new Client({ fetch: fixtureFetch as unknown as typeof fetch }), toasts,
    live: { on: () => () => {}, onreconnect: () => () => {} },
  } as unknown as AppContext);
</script>

<Shell path="/activity/torrents" {toasts}>
  <Torrents />
</Shell>
