<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import TorrentArchiveTable, { type ArchiveRow } from './TorrentArchiveTable.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import { nowDate, NOW } from '../../../storybook/fixtures';

  const hour = 3_600_000;
  const iso = (ago: number) => new Date(NOW - ago).toISOString();
  const hash = (n: number) => n.toString(16).padStart(8, '0').repeat(5);
  const row = (id: number, o: Partial<ArchiveRow>): ArchiveRow => ({
    id, name: 'Harbour.Lights.2024.1080p.WEB-DL', client: 'qbittorrent', infoHash: hash(id), category: 'movies', size: 6.2e9, phase: 'seeding',
    grabbed: true, verdict: 'in-library', firstSeen: iso(20 * 24 * hour), lastSeen: iso(5 * 60_000), inClient: true, private: false, ...o,
  });
  const rows: ArchiveRow[] = [
    row(1, {}),
    row(2, { name: 'The.Long.Haul.S02.1080p.WEB-DL', category: 'tv', size: 41e9, phase: 'stopped' }),
    row(3, { name: 'Night.Ferry.S01E04.720p', category: 'tv', size: 1.1e9, phase: 'stalled', verdict: '' }),
    row(4, { name: 'Tidewater - Low Tide (2019) [FLAC]', category: 'music', size: 4.3e8, phase: 'seed-queued', verdict: 'checking' }),
    row(5, { name: 'Lighthouse.Keepers.2021.2160p', size: 18e9, phase: 'gone', inClient: false, lastSeen: iso(3 * 24 * hour),
      removal: { at: iso(3 * 24 * hour), reason: 'imported and stopped', by: 'automation', filesRemoved: 1, filesKept: 2 } }),
    row(6, { name: 'Linux.Distro.Collection', category: 'lan', grabbed: false, size: 9.8e9, verdict: 'only-copy' }),
    row(7, { name: 'Old.Harbour.Docs.S03.1080p', category: 'tv', size: 22e9, phase: 'gone', inClient: false, verdict: 'unknown', lastSeen: iso(40 * 24 * hour),
      removal: { at: iso(40 * 24 * hour), reason: 'lootarr gave up on this download', by: 'automation', filesRemoved: 9, filesKept: 0 } }),
  ];
  const magnet = (r: ArchiveRow) => `magnet:?xt=urn:btih:${r.infoHash}&dn=${encodeURIComponent(r.name)}&tr=udp%3A%2F%2Ftracker.example%3A1337`;
  const loadmagnet = (r: ArchiveRow) => new Promise<string>((ok) => setTimeout(() => ok(r.id === 3 ? '' : magnet(r)), 300));
  const privateRows = [row(11, { name: 'Members.Only.Concert.2023.1080p.BluRay', private: true, category: 'movies', phase: 'seeding' }), row(12, { name: 'Night.Ferry.S01E04.720p', phase: 'stalled', verdict: '' })];

  const { Story } = defineMeta({
    title: 'Organisms/TorrentArchiveTable',
    component: TorrentArchiveTable,
    tags: ['autodocs'],
    args: { rows, loadmagnet, now: nowDate, height: '30rem' },
  });
</script>

<Story name="Playground" />

<Story name="Mixed rows" asChild>
  <ThemePair>
    <TorrentArchiveTable {rows} {loadmagnet} now={nowDate} height="30rem" hasMore onloadmore={() => {}} />
  </ThemePair>
</Story>

<Story name="Private row" asChild>
  <!-- Open the first row: the magnet stays masked until shown, with the passkey note. The second row has no magnet: copy is off with a tooltip. -->
  <ThemePair>
    <TorrentArchiveTable rows={privateRows} {loadmagnet} now={nowDate} height="24rem" />
  </ThemePair>
</Story>

<Story name="Empty" asChild>
  <ThemePair>
    <TorrentArchiveTable rows={[]} {loadmagnet} now={nowDate} height="18rem" />
    <TorrentArchiveTable rows={[]} filter="removed" {loadmagnet} now={nowDate} height="18rem" />
  </ThemePair>
</Story>

<Story name="Loading" asChild>
  <ThemePair>
    <TorrentArchiveTable rows={[]} loading {loadmagnet} now={nowDate} height="18rem" />
  </ThemePair>
</Story>
