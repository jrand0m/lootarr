<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script module lang="ts">
  import { defineMeta } from '@storybook/svelte-vite';
  import ReleaseSearchTable from './ReleaseSearchTable.svelte';
  import ThemePair from '../../../storybook/ThemePair.svelte';
  import Row from '../../../storybook/Row.svelte';
  import { manyRows, searchNow, searchRows } from '../../../storybook/search-fixtures';

  const now = new Date(searchNow);
  const ongrab = () => {};
  const parseHref = (r: { release: { title: string } }) => `#/search/parse?title=${encodeURIComponent(r.release.title)}`;
  const onnavigate = () => {};
  const { Story } = defineMeta({ title: 'Organisms/ReleaseSearchTable', component: ReleaseSearchTable, tags: ['autodocs'],
    args: { rows: searchRows, now, ongrab, parseHref, onnavigate, mode: 'table', height: '22rem' } });
</script>

<Story name="Playground" />

<Story name="Results" asChild>
  <ThemePair>
    <Row label="Mixed protocols; one release from two indexers (+1, all names on hover); sort on size, age or seeders">
      <div style="width: 100%"><ReleaseSearchTable rows={searchRows} {now} {ongrab} {parseHref} {onnavigate} mode="table" height="22rem" /></div>
    </Row>
  </ThemePair>
</Story>

<Story name="Two thousand rows" asChild>
  <ThemePair>
    <Row label="Virtualised: the DOM holds about one viewport of rows">
      <div style="width: 100%"><ReleaseSearchTable rows={manyRows} {now} {ongrab} {parseHref} {onnavigate} mode="table" height="26rem" /></div>
    </Row>
  </ThemePair>
</Story>

<Story name="Shadow kind" asChild>
  <ThemePair>
    <Row label="The kind is in shadow mode: the row action reads Would grab">
      <div style="width: 100%"><ReleaseSearchTable rows={searchRows.slice(0, 3)} {now} {ongrab} {parseHref} {onnavigate} shadow mode="table" height="14rem" /></div>
    </Row>
  </ThemePair>
</Story>

<Story name="Loading" asChild>
  <ThemePair>
    <Row label="First answers still on their way"><div style="width: 100%"><ReleaseSearchTable rows={[]} loading mode="table" height="14rem" /></div></Row>
  </ThemePair>
</Story>

<Story name="Long CJK and RTL titles" asChild>
  <ThemePair>
    <Row label="Cut to the column, the full title on hover">
      <div style="width: 100%; max-width: 48rem"><ReleaseSearchTable rows={searchRows.slice(3, 5)} {now} {ongrab} mode="table" height="10rem" /></div>
    </Row>
  </ThemePair>
</Story>

<Story name="Phone width" asChild>
  <ThemePair>
    <Row label="Below 768 px the table becomes a list">
      <div style="width: 100%; max-width: 23.4375rem"><ReleaseSearchTable rows={searchRows} {now} {ongrab} {parseHref} {onnavigate} mode="list" height="28rem" /></div>
    </Row>
  </ThemePair>
</Story>
