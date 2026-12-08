<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import TelegramMessage from './TelegramMessage.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import { fixtureNamed, fixtures } from '../../../../telegram/fixtures';
  import { familyName } from '../../../../telegram/marks';

  const mixed = fixtureNamed('status--mixed');
  const shown = [
    mixed,
    fixtureNamed('status--mixed', 'text'),
    ...fixtures.filter((f) => f.picture).slice(0, 1),
    fixtureNamed('status--breach-buttons'),
  ];

  const { Story } = defineMeta({ title: 'Organisms/TelegramMessage', component: TelegramMessage, tags: ['autodocs'], args: { fixture: mixed } });
</script>

<Story name="Playground">
  {#snippet template(args)}<div class="phone"><TelegramMessage {...args} /></div>{/snippet}
</Story>

<Story name="Telegram light and dark" asChild>
  <ThemePair>
    {#each shown as fixture (`${fixture.type}--${fixture.sample}--${fixture.family}`)}
      <Row label={`${fixture.title} · ${familyName(fixture.family)}`}><div class="phone"><TelegramMessage {fixture} /></div></Row>
    {/each}
  </ThemePair>
</Story>

<style>
  .phone { width: 360px; max-width: 100%; }
</style>
