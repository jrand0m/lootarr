<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  AttentionLine: one line under a download's title saying why lootarr will not process it on
  its own ("Not linked to a library item", "In the client's “radarr” category…"), with an
  "Assign…" button when assigning it to a kind and library items can help. A kind in shadow
  mode reads as information, the rest as a warning. The text truncates in tight table cells
  (`compact`) and keeps its full wording in the tooltip; on cards it wraps.
-->
<script lang="ts">
  import Icon from '../../atoms/Icon/Icon.svelte';
  import Button from '../../atoms/Button/Button.svelte';
  import type { Attention } from '../../../assign/model';

  interface Props {
    attention: Attention;
    /** What the download is called, for the button's accessible name. */
    title: string;
    /** Called by the Assign button; no button without it or when assigning cannot help. */
    onassign?: () => void;
    /** One line, truncated (table cells). */
    compact?: boolean;
  }
  let { attention: a, title, onassign, compact = false }: Props = $props();
  const info = $derived(a.reason === 'kind-off');
</script>

<span class={['al', info ? 'info' : 'warn']} class:compact>
  <Icon name={info ? 'shadow' : 'alert-triangle'} size="sm" />
  <span class="msg" title={compact ? a.message : undefined}>{a.message}</span>
  {#if onassign && a.assignable}
    <Button size="sm" variant="ghost" icon="link" aria-label="Assign {title}" onclick={onassign}>Assign…</Button>
  {/if}
</span>

<style>
  .al { display: inline-flex; align-items: center; gap: var(--space-1); min-width: 0; max-width: 100%; font-size: var(--text-xs); }
  .warn { color: var(--tone-warn-ink); }
  .info { color: var(--tone-info-ink); }
  .msg { min-width: 0; overflow-wrap: anywhere; }
  .compact .msg { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .al :global(button) { flex: none; }
</style>
