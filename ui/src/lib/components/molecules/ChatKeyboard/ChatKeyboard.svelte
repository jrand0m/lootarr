<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  ChatKeyboard: the inline keyboard under a bot message, row by row; the keys of a row share
  its width equally. With `limits`, every key of a row past the row limit, past the message's
  button limit or with too much data is marked over. No rows, no keyboard.
-->
<script lang="ts">
  import ChatKey from '../../atoms/ChatKey/ChatKey.svelte';
  import { overLimits } from '../../../../telegram/limits';
  import type { ChatButton, ChatLimits } from '../../../../telegram/types';

  interface Props {
    rows: ChatButton[][];
    /** Marks the keys past these limits. */
    limits?: ChatLimits;
    label?: string;
  }
  let { rows, limits, label = 'Buttons' }: Props = $props();

  const over = $derived(limits ? overLimits(rows, limits) : undefined);
</script>

{#if rows.length}
  <div class="keyboard" role="group" aria-label={label}>
    {#each rows as row, i (i)}
      <div class="row">
        {#each row as button, j (j)}<ChatKey {button} over={!!(over?.rows[i] || over?.keys[i][j])} />{/each}
      </div>
    {/each}
  </div>
{/if}

<style>
  .keyboard { display: grid; gap: var(--space-1); }
  .row { display: flex; gap: var(--space-1); }
</style>
