<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Settings › Book metadata (view): the book metadata provider and its health, and the metadata
  profiles that decide which works are wanted on their own; built-in profiles are locked.
  Data and actions come from the routed screen or a story.
-->
<script lang="ts">
  import SettingsPage from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import StatusBadge from '../../../lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import BoolField from '../../../lib/components/molecules/BoolField/BoolField.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import ErrorState from '../../../lib/components/molecules/ErrorState/ErrorState.svelte';
  import ListField from '../../../lib/components/molecules/ListField/ListField.svelte';
  import NumberField from '../../../lib/components/molecules/NumberField/NumberField.svelte';
  import TextField from '../../../lib/components/molecules/TextField/TextField.svelte';
  import DataTable, { type Column } from '../../../lib/components/organisms/DataTable/DataTable.svelte';
  import Drawer from '../../../lib/components/organisms/Drawer/Drawer.svelte';
  import type { BookMetadataProfile, BookMetadataProfileView, HealthStatus } from '../../api/types';
  import { settingsSections } from './sections';

  /** The book metadata provider as Health sees it. */
  export interface ProviderState { name: string; status: HealthStatus; detail?: string; href: string }

  interface Props {
    rows: BookMetadataProfileView[];
    provider?: ProviderState;
    /** Books are off in the config: nothing here applies yet. */
    disabled?: boolean;
    loading?: boolean;
    error?: { message: string; label: string };
    /** Story state: the editor open on this key ("" = a new profile), with these errors. */
    editing?: string;
    editErrors?: Record<string, string>;
    onretry?: () => void;
    /** Resolves with field errors, or nothing when saved. */
    onsave?: (p: BookMetadataProfile, isNew: boolean) => Promise<Record<string, string> | void>;
    ondelete?: (key: string) => void;
  }
  let { rows, provider, disabled = false, loading = false, error, editing, editErrors = {}, onretry, onsave, ondelete }: Props = $props();

  const blank: BookMetadataProfile = { key: '', name: '', minPages: 0, languages: [], excludeCollections: true, builtin: false };
  // svelte-ignore state_referenced_locally
  let open = $state(editing !== undefined);
  // svelte-ignore state_referenced_locally
  let isNew = $state(editing === '');
  // svelte-ignore state_referenced_locally
  let doc = $state<BookMetadataProfile>({ ...(rows.find((r) => r.key === editing) ?? blank) });
  // svelte-ignore state_referenced_locally
  let errors = $state<Record<string, string>>(editErrors);
  let saving = $state(false);

  function edit(p?: BookMetadataProfileView) {
    doc = p ? { ...p, languages: [...(p.languages ?? [])] } : { ...blank, languages: [] };
    isNew = !p;
    errors = {};
    open = true;
  }
  async function save() {
    saving = true;
    try {
      const e = await onsave?.({ ...doc, minPages: doc.minPages ?? 0 }, isNew);
      errors = e ?? {};
      if (!e) open = false;
    } finally {
      saving = false;
    }
  }

  const columns: Column<BookMetadataProfileView>[] = [
    { id: 'name', label: 'Profile', phone: 'title', value: (p) => p.name },
    { id: 'pages', label: 'Minimum pages', width: '8rem', phone: 'hidden', value: (p) => (p.minPages ? String(p.minPages) : 'Any') },
    { id: 'languages', label: 'Languages', width: '9rem', phone: 'meta', value: (p) => p.languages?.join(', ') || 'Any' },
    { id: 'collections', label: 'Collections', width: '8rem', phone: 'hidden', value: (p) => (p.excludeCollections ? 'Left out' : 'Included') },
    { id: 'use', label: 'Used by', width: '7rem', align: 'end', phone: 'trailing', value: (p) => `${p.inUse} authors` },
  ];
</script>

{#snippet cell(p: BookMetadataProfileView, c: Column<BookMetadataProfileView>)}
  {#if c.id === 'name'}<span class="name">{p.name}{#if p.builtin}<StatusBadge icon="lock" label="Built in" tone="neutral" size="sm" />{/if}</span>
  {:else}{c.value?.(p)}{/if}
{/snippet}

<SettingsPage sections={settingsSections()} current="metadata-books" title="Book metadata"
  description="Where book details come from, and which works are wanted on their own when an author is followed.">
  {#snippet actions()}<Button variant="primary" icon="plus" disabled={disabled} onclick={() => edit()}>New profile</Button>{/snippet}
  <div class="page">
    {#if disabled}
      <EmptyState title="Books are turned off" icon="book" level={2}>
        Set the book media kind to active or shadow under mediaKinds in the config (Settings › General shows where it lives); these settings apply once it is on.
        {#snippet actions()}<Button href="#/settings/general">Open General</Button>{/snippet}
      </EmptyState>
    {:else}
      <section aria-labelledby="provider-h">
        <h2 id="provider-h">Provider</h2>
        {#if provider}
          <p class="provider"><span class="name">{provider.name}</span><StatusBadge family="health" value={provider.status} detail={provider.detail} />
            <a href={provider.href}>Settings and refresh cadence</a></p>
        {:else}
          <EmptyState size="sm" title="No book metadata provider yet" icon="plug" level={3}>
            Add Open Library to read authors, works, editions and covers; it is free and needs no key.
            {#snippet actions()}<Button href="#/settings/plugins">Add a provider</Button>{/snippet}
          </EmptyState>
        {/if}
      </section>
      <section aria-labelledby="profiles-h">
        <h2 id="profiles-h">Metadata profiles</h2>
        {#if error}
          <ErrorState size="sm" title="The profiles did not load" code={error.label} {onretry} level={3}>{error.message}</ErrorState>
        {:else}
          <DataTable label="Book metadata profiles" {rows} {columns} {cell} rowKey={(p) => p.key} noun="profile" {loading}
            rowActions={(p) => p.builtin ? [{ id: 'edit', label: 'View', icon: 'eye' }] : [{ id: 'edit', label: 'Edit', icon: 'pencil' }, { id: 'delete', label: 'Delete', icon: 'trash', danger: true, group: 'd' }]}
            onaction={(id, p) => (id === 'delete' ? ondelete?.(p.key) : edit(p))} onopen={(p) => edit(p)}
            height="calc({Math.max(rows.length, 2)} * 2.75rem + 3rem)" />
        {/if}
      </section>
    {/if}
  </div>
</SettingsPage>

<Drawer bind:open title={isNew ? 'New metadata profile' : doc.builtin ? doc.name : `Edit ${doc.name}`} subtitle={doc.builtin ? 'Built-in profiles are locked; duplicate one by creating a new profile.' : undefined} size="sm">
  <div class="form">
    <TextField label="Name" bind:value={doc.name} error={errors.name} disabled={doc.builtin} required />
    <NumberField label="Minimum pages" bind:value={doc.minPages} error={errors.minPages} min={0} disabled={doc.builtin}
      help="Works with fewer pages (short stories, samplers) are not wanted on their own; 0 keeps every length." />
    <ListField label="Languages" itemLabel="language" bind:value={() => doc.languages ?? [], (v) => (doc.languages = v)} error={errors.languages}
      placeholder="eng" disabled={doc.builtin} help="ISO 639-2 codes such as eng or fra; empty keeps every language." />
    <BoolField label="Leave out collections and omnibus editions" bind:checked={doc.excludeCollections} disabled={doc.builtin} error={errors.excludeCollections} />
  </div>
  {#snippet footer()}
    <Button onclick={() => (open = false)}>{doc.builtin ? 'Close' : 'Cancel'}</Button>
    {#if !doc.builtin}<Button variant="primary" loading={saving} disabled={saving} onclick={save}>{isNew ? 'Create profile' : 'Save'}</Button>{/if}
  {/snippet}
</Drawer>

<style>
  .page { display: grid; gap: var(--space-6); }
  h2 { margin: 0 0 var(--space-3); font-size: var(--text-lg); font-weight: var(--weight-semibold); }
  .provider { display: flex; align-items: center; gap: var(--space-3); flex-wrap: wrap; margin: 0; }
  .provider a { color: var(--accent-ink); }
  .name { display: inline-flex; align-items: center; gap: var(--space-2); font-weight: var(--weight-medium); }
  .form { display: grid; gap: var(--space-4); }
</style>
