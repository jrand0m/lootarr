<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  ChatSpan: one run of a bot message's text as the chat shows it: plain, bold, italic, code
  (monospace, with the look of text a tap copies) or a link. A link opens an https page in a new
  tab; any other address shows as plain text. Text is always text, never markup. A message
  preview can recolour it through `--chat-link`, `--chat-code` and `--chat-code-ink`.
-->
<script lang="ts">
  import { httpsOnly } from '../../../../telegram/links';
  import type { ChatSpan as Span } from '../../../../telegram/types';

  interface Props {
    span: Span;
  }
  let { span }: Props = $props();

  const href = $derived(span.style === 'link' ? httpsOnly(span.url) : undefined);
</script>

{#if href}<a {href} target="_blank" rel="noopener noreferrer">{span.text}</a>
{:else if span.style === 'bold'}<strong>{span.text}</strong>
{:else if span.style === 'italic'}<em>{span.text}</em>
{:else if span.style === 'code'}<code>{span.text}</code>
{:else}{span.text}{/if}

<style>
  a { color: var(--chat-link, var(--accent-ink)); text-underline-offset: 0.15em; }
  strong { font-weight: var(--weight-semibold); }
  code {
    padding: 0 0.2em;
    border-radius: var(--radius-xs);
    background: var(--chat-code, var(--surface-sunken));
    color: var(--chat-code-ink, var(--ink));
    font-family: var(--font-mono);
    font-size: 0.92em;
    cursor: copy;
  }
</style>
