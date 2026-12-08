<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  ChatViewWidget: preview of one bot message in the chat: an optional picture with the lines as
  its caption, then the inline keyboard (press buttons as buttons, page buttons as links that
  open in a new tab). Text is shown as text, never as markup.
-->
<script lang="ts">
  import ChatBubble from '../lib/components/molecules/ChatBubble/ChatBubble.svelte';
  import ChatKeyboard from '../lib/components/molecules/ChatKeyboard/ChatKeyboard.svelte';
  import type { ChatViewData } from './types';

  interface Props {
    data: ChatViewData;
  }
  let { data }: Props = $props();

  const photo = $derived(data.photo && { source: data.photo.src, title: data.photo.title, kind: data.photo.kind });
</script>

<div class="view">
  <ChatBubble lines={data.lines} {photo} />
  <ChatKeyboard rows={data.buttons} />
</div>

<style>
  .view { display: grid; gap: var(--space-1); }
</style>
