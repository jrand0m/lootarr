<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  ChatBubble: the body of one bot message: its lines, span by span. With a photo the picture
  leads and the lines become its caption; a picture with no source shows the title's initials on
  the kind's colour. An empty line keeps its height. A message preview can recolour the bubble
  through `--chat-bubble` and `--chat-ink`.
-->
<script lang="ts">
  import Artwork from '../../atoms/Artwork/Artwork.svelte';
  import ChatSpan from '../../atoms/ChatSpan/ChatSpan.svelte';
  import type { MediaKind } from '../../../tokens';
  import type { ChatSpan as Span } from '../../../../telegram/types';

  interface Props {
    lines: Span[][];
    photo?: { source?: string | null; title: string; kind: MediaKind };
  }
  let { lines, photo }: Props = $props();
</script>

<article class="bubble" class:photo={!!photo}>
  {#if photo}
    <div class="picture">
      <Artwork src={photo.source} title={photo.title} kind={photo.kind} shape={photo.kind === 'music' ? 'cover' : 'poster'} width={180} eager />
    </div>
  {/if}
  <div class="caption">
    {#each lines as line, i (i)}
      <p>{#each line as span, j (j)}<ChatSpan {span} />{/each}</p>
    {/each}
  </div>
</article>

<style>
  .bubble {
    overflow: hidden;
    border-radius: var(--radius-lg);
    background: var(--chat-bubble, var(--surface-raised));
    color: var(--chat-ink, var(--ink));
    box-shadow: var(--shadow-sm);
  }
  .picture { display: flex; justify-content: center; padding: var(--space-3); background: var(--surface-sunken); }
  .caption { padding: var(--space-2) var(--space-3); font-size: var(--text-sm); line-height: 1.45; }
  .caption p { margin: 0; min-height: 1.45em; overflow-wrap: anywhere; white-space: pre-wrap; }
</style>
