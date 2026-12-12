<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import LogViewer from './LogViewer.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import LogViewerDemo from '../../../storybook/LogViewerDemo.svelte';
  import { logLines } from '../../../storybook/log-lines';
  import { expect, userEvent, within } from 'storybook/test';

  const many = logLines(50_000);
  const some = logLines(60);
  const more = [...some, ...logLines(12, 60)];

  const { Story } = defineMeta({ title: 'Organisms/LogViewer', component: LogViewer, tags: ['autodocs'] });
</script>

<Story name="Playground" asChild>
  <LogViewerDemo />
</Story>

<Story name="All states" asChild>
  <ThemePair>
    <Row label="Live tail, following"><div style="width: 100%"><LogViewerDemo /></div></Row>
    <Row label="50,000 lines, filtered to warnings and errors"><div style="width: 100%"><LogViewer lines={many} minLevel="warn" connection="live" height="18rem" /></div></Row>
    <Row label="Text filter with highlights, paused"><div style="width: 100%"><LogViewer lines={some} text="indexer" following={false} connection="reconnecting" height="14rem" /></div></Row>
    <Row label="Nothing matches"><div style="width: 100%"><LogViewer lines={some} text="no such words" height="10rem" /></div></Row>
    <Row label="No lines yet, disconnected"><div style="width: 100%"><LogViewer lines={[]} connection="offline" height="10rem" /></div></Row>
  </ThemePair>
</Story>

<Story name="Paused with new lines" asChild>
  <LogViewer lines={more} following={false} minLevel="trace" connection="live" height="14rem" />
</Story>

<Story name="With file download" asChild>
  <LogViewer lines={some} fileHref="#log-file" connection="live" height="14rem" />
</Story>

<Story name="Dropped lines" asChild>
  <LogViewer lines={some} dropped={37} connection="live" height="14rem" />
</Story>

<Story name="Space toggles pause" asChild play={async ({ canvasElement }) => {
  const c = within(canvasElement);
  await userEvent.keyboard(' ');
  await expect(c.getByText('Paused')).toBeTruthy();
  await userEvent.keyboard(' ');
  await expect(c.getByRole('button', { name: 'Pause' })).toBeTruthy();
}}>
  <LogViewer lines={some} connection="live" height="14rem" />
</Story>
