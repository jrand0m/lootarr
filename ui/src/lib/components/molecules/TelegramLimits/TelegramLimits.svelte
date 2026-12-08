<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  TelegramLimits: how much of each platform limit a bot message uses: characters of the text (or
  of the caption with a picture), the fullest row and the rows, all buttons, and the largest
  button data in bytes. Each is a meter that turns amber near its limit; a limit gone over turns
  red and carries an "Over" badge.
-->
<script lang="ts">
  import Meter from '../../atoms/Meter/Meter.svelte';
  import StatusBadge from '../../atoms/StatusBadge/StatusBadge.svelte';
  import { limitItems, measure } from '../../../../telegram/limits';
  import type { ChatLimits, ChatMessage } from '../../../../telegram/types';

  interface Props {
    message: ChatMessage;
    limits: ChatLimits;
  }
  let { message, limits }: Props = $props();

  const items = $derived(limitItems(measure(message, limits), limits));
</script>

<dl class="limits">
  {#each items as item (item.key)}
    <div class="item">
      <dt>{item.label}</dt>
      <dd>
        <Meter label={item.label} value={item.value} max={item.max} warnAt={0.9} errorAt={item.over ? 0 : undefined} valueText={item.text} />
        <span class="value">{item.text}</span>
        {#if item.over}<StatusBadge family="limit" value="over" size="sm" />{/if}
      </dd>
    </div>
  {/each}
</dl>

<style>
  .limits { display: grid; gap: var(--space-1-5); margin: 0; font-size: var(--text-xs); }
  .item { display: grid; grid-template-columns: 9.5rem 1fr; align-items: center; gap: var(--space-2); }
  dt { color: var(--ink-muted); }
  dd { display: flex; align-items: center; gap: var(--space-2); margin: 0; min-width: 0; }
  dd :global(.meter) { flex: 1; min-width: 3rem; }
  .value { color: var(--ink); font-variant-numeric: tabular-nums; white-space: nowrap; }
</style>
