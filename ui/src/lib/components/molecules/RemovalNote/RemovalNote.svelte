<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  RemovalNote: one compact line on how a torrent left its download client: the removed badge, the
  client, the reason in plain words, the files kept because the library uses them and the files
  deleted, when, and who removed it. Static (nothing moves), so it reads the same under reduced motion.
  `removalParts` gives the same words as text for places that take a plain line (timelines).
-->
<script lang="ts" module>
  export interface RemovalNoteProps {
    at: Date | string | number;
    /** The client it left: "qbittorrent". */
    client?: string;
    /** Why, in plain words: "imported and stopped". */
    reason?: string;
    /** Who removed it: "you", "automation". */
    by?: string;
    filesRemoved?: number;
    filesKept?: number;
  }

  const files = (n: number) => `${n.toLocaleString('en')} ${n === 1 ? 'file' : 'files'}`;

  /** The note's words after the badge: "from qbittorrent", the reason, the file counts and "by you"; empty parts left out. */
  export function removalParts(n: Omit<RemovalNoteProps, 'at'>): string[] {
    return [
      n.client ? `from ${n.client}` : '',
      n.reason ?? '',
      n.filesKept ? `${files(n.filesKept)} kept (library)` : '',
      n.filesRemoved ? `${files(n.filesRemoved)} deleted` : '',
      n.by ? `by ${n.by}` : '',
    ].filter(Boolean);
  }

  /** The whole note as one line: "Removed from qbittorrent · imported and stopped · 3 files kept (library)". */
  export const removalText = (n: Omit<RemovalNoteProps, 'at'>) => ['Removed', ...removalParts(n)].join(' · ').replace('Removed · from', 'Removed from');
</script>

<script lang="ts">
  import StatusBadge from '../../atoms/StatusBadge/StatusBadge.svelte';
  import Timestamp from '../../atoms/Timestamp/Timestamp.svelte';

  interface Props extends RemovalNoteProps {
    /** Fixed "now" for stories and tests. */
    now?: Date;
  }
  let { at, client, reason, by, filesRemoved = 0, filesKept = 0, now }: Props = $props();

  const parts = $derived(removalParts({ client, reason, by, filesRemoved, filesKept }));
</script>

<p class="rn">
  <StatusBadge family="download" value="removed" size="sm" />
  {#each parts as part, i (i)}
    {#if i > 0 || !part.startsWith('from ')}<span class="sep" aria-hidden="true">·</span>{/if}<span class="part" class:kept={part.endsWith('kept (library)')}>{part}</span>
  {/each}
  <span class="sep" aria-hidden="true">·</span><Timestamp value={at} {now} />
</p>

<style>
  .rn { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-0-5) var(--space-1-5); font-size: var(--text-sm); color: var(--ink-muted); min-width: 0; }
  .kept { color: var(--ink); font-weight: var(--weight-medium); }
  .sep { color: var(--ink-subtle); }
</style>
