<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  TelegramMessage: one golden message of the chat bot as Telegram shows it: the bubble with its
  picture or text, the inline keyboard, then how much of each platform limit it uses. The chat
  wears Telegram's own light or dark look, following the surrounding theme; keys past a limit are
  marked. The preview never fetches a picture: it shows the title's initials on the kind's colour.
-->
<script lang="ts">
  import ChatBubble from '../../molecules/ChatBubble/ChatBubble.svelte';
  import ChatKeyboard from '../../molecules/ChatKeyboard/ChatKeyboard.svelte';
  import TelegramLimits from '../../molecules/TelegramLimits/TelegramLimits.svelte';
  import type { ChatFixture } from '../../../../telegram/types';

  interface Props {
    fixture: ChatFixture;
  }
  let { fixture }: Props = $props();

  const message = $derived(fixture.message);
</script>

<figure class="telegram">
  <div class="chat">
    <ChatBubble lines={message.lines} photo={fixture.picture} />
    <ChatKeyboard rows={message.buttons ?? []} limits={fixture.limits} />
  </div>
  <figcaption class="limits">
    <TelegramLimits {message} limits={fixture.limits} />
  </figcaption>
</figure>

<style>
  /* Telegram's chat colours, light and dark, scoped to the preview. */
  .telegram {
    --chat-wall: light-dark(#a7c4a0, #0e1621);
    --chat-bubble: light-dark(#ffffff, #182533);
    --chat-ink: light-dark(#000000, #f1f4f7);
    --chat-link: light-dark(#1a6dae, #7cc0f5);
    --chat-code: light-dark(#edf1f5, #22364a);
    --chat-code-ink: light-dark(#1f2937, #e6edf3);
    --chat-key: light-dark(#4e7558, #2b5278);
    --chat-key-ink: #ffffff;
    display: grid;
    gap: var(--space-2);
    margin: 0;
  }
  .chat {
    display: grid;
    gap: var(--space-1);
    padding: var(--space-3) var(--space-2);
    border-radius: var(--radius-lg);
    background: var(--chat-wall);
  }
  .limits { padding: 0 var(--space-1); }
</style>
