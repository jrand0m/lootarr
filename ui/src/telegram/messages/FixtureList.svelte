<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Story helper: golden bot messages at Telegram's phone width (360 px), light and dark side by
  side, each labelled with its sample's title and family. A type the bot has not written yet
  gets a row that says so.
-->
<script lang="ts">
  import TelegramMessage from '../../lib/components/organisms/TelegramMessage/TelegramMessage.svelte';
  import ThemePair from '../../lib/storybook/ThemePair.svelte';
  import Row from '../../lib/storybook/Row.svelte';
  import { familyName } from '../marks';
  import type { ChatFixture } from '../types';

  interface Props {
    fixtures: ChatFixture[];
    /** Types with no golden message yet. */
    missing?: string[];
    /** Names the light and dark panels when a page shows several lists. */
    label?: string;
  }
  let { fixtures, missing = [], label }: Props = $props();
</script>

<ThemePair {label}>
  {#each fixtures as fixture (`${fixture.type}--${fixture.sample}--${fixture.family}`)}
    <Row label={`${fixture.title} · ${familyName(fixture.family)}`}>
      <div class="phone"><TelegramMessage {fixture} /></div>
    </Row>
  {/each}
  {#each missing as type (type)}
    <Row label={`Messages of type “${type}”`}>
      <p class="empty">The bot's tests have written no sample of this type yet; each one shows here as soon as they do.</p>
    </Row>
  {/each}
</ThemePair>

<style>
  .phone { width: 360px; max-width: 100%; }
  .empty { margin: 0; max-width: 360px; font-size: var(--text-sm); color: var(--ink-muted); }
</style>
