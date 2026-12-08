<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  ChatKey: one inline button under a bot message. A press key is a button; a key with an https
  page is a link that opens it in a new tab (a key that is only "↗" is named "Open the page to
  check it"). `over` marks a key past a platform limit with a dashed danger outline and says so
  to screen readers. A message preview can recolour it through `--chat-key` and `--chat-key-ink`.
-->
<script lang="ts">
  import { httpsOnly } from '../../../../telegram/links';
  import type { ChatButton } from '../../../../telegram/types';

  interface Props {
    button: ChatButton;
    /** Past a platform limit: too many buttons, or too much data. */
    over?: boolean;
  }
  let { button, over = false }: Props = $props();

  const href = $derived(httpsOnly(button.url));
  const page = $derived(button.label === '↗' ? 'the page to check it' : button.label);
  const note = ', over the limit';
</script>

{#if href}
  <a class="key" class:over {href} target="_blank" rel="noopener noreferrer" aria-label="Open {page}{over ? note : ''}">{button.label}</a>
{:else}
  <button class="key" class:over type="button">{button.label}{#if over}<span class="visually-hidden">{note}</span>{/if}</button>
{/if}

<style>
  .key {
    flex: 1 1 0;
    min-width: 0;
    min-height: var(--control-h-md);
    padding: var(--space-2);
    border: 0;
    border-radius: var(--radius-md);
    background: var(--chat-key, var(--surface-sunken));
    color: var(--chat-key-ink, var(--ink));
    font: inherit;
    font-size: var(--text-sm);
    font-weight: var(--weight-medium);
    line-height: var(--leading-snug);
    text-align: center;
    text-decoration: none;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    cursor: pointer;
  }
  .over { outline: 2px dashed var(--tone-error-solid); outline-offset: 1px; }
  @media (width < 48rem), (pointer: coarse) {
    .key { min-height: var(--control-h-lg); }
  }
</style>
