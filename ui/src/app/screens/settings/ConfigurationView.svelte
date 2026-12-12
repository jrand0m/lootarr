<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Settings › Configuration: where the configuration comes from, how and when it was last applied,
  how to change it, what was ignored or warned about, and the export of everything (config file
  and web UI objects, secrets as references) as YAML or environment variables to copy or download.
  Presentational: data and actions come in as props, so the routed screen and its story share it.
-->
<script lang="ts">
  import CopyableValue from '../../../lib/components/atoms/CopyableValue/CopyableValue.svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Switch from '../../../lib/components/atoms/Switch/Switch.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import CodeViewer from '../../../lib/components/molecules/CodeViewer/CodeViewer.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import PropertyList, { type Property } from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import SegmentedControl from '../../../lib/components/molecules/SegmentedControl/SegmentedControl.svelte';
  import SettingsPage from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
  import type { ConfigStatus } from '../../api/types';
  import { exportName, onDefaults, requiredVars, statusItems, type ExportFormat } from './configuration';
  import { settingsSections } from './sections';

  interface Props {
    status?: ConfigStatus;
    /** The export in the chosen format, when loaded. */
    exported?: string;
    format: ExportFormat;
    /** The export also lists settings left at their defaults. */
    full: boolean;
    onformat: (f: ExportFormat) => void;
    onfull: (on: boolean) => void;
    loading?: boolean;
    error?: { message: string; label: string };
    onretry?: () => void;
    now?: Date;
  }
  let { status, exported, format, full, onformat, onfull, loading, error, onretry, now }: Props = $props();

  const items = $derived(status ? statusItems(status) : []);
  const vars = $derived(exported ? requiredVars(exported) : []);
  const last = $derived(status?.lastApply);
  const formats = [{ value: 'yaml', label: 'YAML' }, { value: 'env', label: 'Environment' }];
</script>

{#snippet value(p: Property)}
  {#if p.key === 'lastApply' && last}
    <span class="apply">
      <StatusBadge label={last.outcome === 'applied' ? 'Applied' : 'Not applied'} tone={last.outcome === 'applied' ? 'ok' : 'error'} size="sm" appearance="plain" />
      <Timestamp value={last.at} {now} />
      <span class="muted">{p.value}</span>
    </span>
  {/if}
{/snippet}

<SettingsPage sections={settingsSections()} current="configuration" title="Configuration"
  description="Where lootarr's configuration comes from, and all of it as one file to keep or move.">
  {#if loading}
    <Skeleton lines={6} />
  {:else if error}
    <ErrorState title="The configuration status did not load" code={error.label} {onretry} level={2}>{error.message}</ErrorState>
  {:else if status}
    {#if last?.outcome === 'failed'}
      <Banner tone="error" title="The last change was not applied">{last.detail.error ?? 'The config file could not be read.'} lootarr keeps running with the last good configuration.</Banner>
    {/if}
    {#if onDefaults(status)}
      <Banner tone="info" title="Built-in defaults: nothing is managed">Everything here is set in the web UI. Download the export below as a starting file, then point lootarr at it.</Banner>
    {/if}
    {#if status.source.ignored?.length}
      <Banner tone="warn" title="Ignored because the config file wins">{status.source.ignored.join(', ')}</Banner>
    {/if}
    {#each status.warnings as w (w)}<Banner tone="warn" title="Warning">{w}</Banner>{/each}

    <section class="block" aria-labelledby="cf-source">
      <h2 id="cf-source">Source</h2>
      <PropertyList items={items} {value} label="Configuration source" />
    </section>

    <section class="block" aria-labelledby="cf-export">
      <h2 id="cf-export">Export</h2>
      <p class="help">Everything from the config file and from the web UI. Secrets appear as <code>{'${env:NAME}'}</code> references, never in clear.</p>
      <div class="row">
        <SegmentedControl options={formats} value={format} label="Export format" onchange={(v) => onformat(v as ExportFormat)} />
        <Switch checked={full} label="Include defaults" onchange={onfull} />
      </div>
      {#if exported === undefined}
        <Skeleton lines={8} />
      {:else}
        <CodeViewer code={exported} language={format} filename={exportName(format)} maxHeight="28rem" />
      {/if}
      {#if vars.length}
        <h3>Variables the export needs</h3>
        <div class="vars">{#each vars as v (v)}<CopyableValue value={v} label="Variable {v}" mono />{/each}</div>
      {/if}
    </section>
  {/if}
</SettingsPage>

<style>
  .block { display: grid; gap: var(--space-3); min-width: 0; }
  h2 { font-size: var(--text-lg); margin-top: var(--space-2); }
  h3 { font-size: var(--text-md); }
  .help { color: var(--ink-muted); font-size: var(--text-md); max-width: var(--measure); }
  .muted { color: var(--ink-muted); }
  .row { display: flex; align-items: center; gap: var(--space-4); flex-wrap: wrap; }
  .apply { display: inline-flex; align-items: center; gap: var(--space-2); flex-wrap: wrap; }
  .vars { display: grid; gap: var(--space-2); min-width: 0; }
  code { font-family: var(--font-mono); font-size: var(--text-sm); }
</style>
