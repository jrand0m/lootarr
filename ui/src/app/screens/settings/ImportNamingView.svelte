<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Settings › Import & naming: per media kind that is not disabled, the naming templates in effect
  (locked where the config file sets them), rename and colon handling, and what sample titles
  become; then how imports place files and what the recycle rules do. Read-only: naming lives in
  the config file. Presentational: data comes in as props.
-->
<script lang="ts">
  import MediaKindIcon from '../../../lib/components/atoms/MediaKindIcon/MediaKindIcon.svelte';
  import ManagedValue from '../../../lib/components/atoms/ManagedValue/ManagedValue.svelte';
  import Skeleton from '../../../lib/components/atoms/Skeleton/Skeleton.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import PropertyList, { type Property } from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import TemplateInput from '../../../lib/components/molecules/TemplateInput/TemplateInput.svelte';
  import DataTable, { type Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import SettingsPage from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
  import type { KindNaming, NamingExample, NamingView } from '../../api/types';
  import { importFacts, kindTitle, namingFacts, ruleTone, templateTokens } from './naming';
  import { settingsSections } from './sections';

  interface Props {
    view?: NamingView;
    loading?: boolean;
    error?: { message: string; label: string };
    onretry?: () => void;
  }
  let { view, loading, error, onretry }: Props = $props();

  const exampleColumns = (k: KindNaming): Column<NamingExample>[] => [
    { id: 'sample', label: 'Sample', width: '11rem', value: (e) => e.sample, phone: 'title' },
    { id: 'folder', label: 'Folder', value: (e) => e.folder, phone: 'meta' },
    ...(k.examples.some((e) => e.sub) ? [{ id: 'sub', label: 'Inner folder', value: (e: NamingExample) => e.sub ?? '', phone: 'hidden' as const }] : []),
    { id: 'file', label: 'File', value: (e) => e.file, phone: 'meta' },
  ];
</script>

{#snippet ruleValue(p: Property)}
  {#if p.custom}
    <span class="rule"><StatusBadge label={String(p.value)} tone={ruleTone(String(p.value))} size="sm" appearance="plain" />
      {#if view?.import.managedBy[p.key]}<ManagedValue value="" managed={view.import.managedBy[p.key]} />{/if}</span>
  {/if}
{/snippet}

<SettingsPage sections={settingsSections()} current="import" title="Import & naming"
  description="How lootarr names folders and files and how it brings downloads into the library. Change these in the config file.">
  {#if loading}
    <Skeleton lines={8} />
  {:else if error}
    <ErrorState title="Naming did not load" code={error.label} {onretry} level={2}>{error.message}</ErrorState>
  {:else if view}
    {#each view.kinds as k (k.kind)}
      <section class="block" aria-labelledby="nm-{k.kind}">
        <h2 id="nm-{k.kind}"><MediaKindIcon kind={k.kind} /> {kindTitle(k.kind)}</h2>
        {#if !k.templates.length}
          <p class="help">Books keep the names they arrive with.</p>
        {:else}
          <PropertyList items={namingFacts(k)} label="{kindTitle(k.kind)} naming" />
          <div class="templates">
            {#each k.templates as t (t.field)}
              <div class="template">
                <TemplateInput label={t.label} value={t.template} tokens={templateTokens(t.template)} samples={[]} readonly />
                {#if t.managedBy}<ManagedValue value="Set in the config file" managed={t.managedBy} />{/if}
                <p class="help">{t.doc}</p>
              </div>
            {/each}
          </div>
          <DataTable rows={k.examples} columns={exampleColumns(k)} rowKey={(e) => e.sample} label="{kindTitle(k.kind)} examples" noun="example" height="auto" />
        {/if}
      </section>
    {:else}
      <EmptyState title="Every media kind is disabled" icon="film" level={2}>Turn a kind on in General to see its naming.</EmptyState>
    {/each}

    <section class="block" aria-labelledby="nm-import">
      <h2 id="nm-import">Imports</h2>
      <PropertyList items={importFacts(view.import)} value={ruleValue} label="Import behaviour" />
      <Banner tone="info" title="Recycled files wait {view.import.recycleDays} days">Replaced and deleted files go to the recycle folder first, so a mistake can be undone.</Banner>
    </section>
  {/if}
</SettingsPage>

<style>
  .block { display: grid; gap: var(--space-3); min-width: 0; }
  h2 { display: flex; align-items: center; gap: var(--space-2); font-size: var(--text-lg); margin-top: var(--space-2); }
  .help { color: var(--ink-muted); font-size: var(--text-sm); max-width: var(--measure); }
  .templates { display: grid; gap: var(--space-3); min-width: 0; }
  .template { display: grid; gap: var(--space-1); min-width: 0; }
  .rule { display: inline-flex; align-items: center; gap: var(--space-2); }
</style>
