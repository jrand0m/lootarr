<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Manual book import (Drawer): why the download waits, the book and edition to file it under
  (any book of the same author), and the files in part order (drag, or move with the keyboard).
  Import hands the choice to the importer; data and the import call come from the caller.
-->
<script lang="ts">
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import EnumField from '../../../lib/components/molecules/EnumField/EnumField.svelte';
  import PropertyList from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import Drawer from '../../../lib/components/organisms/Drawer/Drawer.svelte';
  import OrderedListEditor, { type OrderedItem } from '../../../lib/components/organisms/OrderedListEditor/OrderedListEditor.svelte';
  import { formatBytes } from '../../../lib/format/quantity';
  import type { BookEdition, BookPendingImport } from '../../api/types';
  import { formatLabel, importReason, partLabel } from '../../books';

  /** A book of the author the download may be filed under. */
  export interface UnitChoice { unitId: number; label: string; editions: BookEdition[] }
  export interface ImportChoice { unitId: number; editionId: number; order: string[] }

  interface Props {
    open?: boolean;
    pending: BookPendingImport;
    units: UnitChoice[];
    /** Resolves with a refusal to show, or nothing when the import ran. */
    onimport: (c: ImportChoice) => Promise<string | void>;
    onclose?: () => void;
  }
  let { open = $bindable(true), pending, units, onimport, onclose }: Props = $props();

  // svelte-ignore state_referenced_locally
  let unitId = $state(String(pending.unit.id));
  // svelte-ignore state_referenced_locally
  let editionId = $state(String(pending.candidates[0]?.editionId ?? ''));
  // svelte-ignore state_referenced_locally
  let order = $state<OrderedItem[]>(pending.files.map((f) => ({ id: f.rel, label: f.rel.split('/').pop() ?? f.rel, detail: `${formatBytes(f.size)} · ${f.rel}` })));
  let refusal = $state<string | undefined>();
  let saving = $state(false);

  const unit = $derived(units.find((u) => String(u.unitId) === unitId));
  const parts = $derived(order.map((it, i) => ({ ...it, detail: `${partLabel(order.length > 1 ? i + 1 : 0, order.length)} · ${it.detail?.split(' · ').slice(-2).join(' · ')}` })));
  const evidence: Record<string, string> = { isbn: 'ISBN in the file', tags: 'Title and author tags', names: 'File and release names', owner: 'Your choice' };

  async function run() {
    saving = true;
    refusal = undefined;
    try {
      refusal = (await onimport({ unitId: Number(unitId), editionId: Number(editionId) || 0, order: order.map((o) => o.id) })) || undefined;
      if (!refusal) open = false;
    } finally {
      saving = false;
    }
  }
</script>

<Drawer bind:open title="Manual import" subtitle="{pending.author.name} – {pending.work.title}" size="lg" onclose={() => onclose?.()}>
  <div class="imp">
    <Banner tone={pending.reason === 'different-book' ? 'warn' : 'info'} icon={pending.reason === 'different-book' ? 'alert-triangle' : 'info'}
      title={pending.reason === 'different-book' ? 'This looks like another book' : 'This import needs your choice'}>{importReason(pending)}</Banner>
    {#if pending.candidates.length}
      <PropertyList label="What lootarr found" items={pending.candidates.map((c, i) => ({
        key: String(i), label: evidence[c.evidence] ?? c.evidence, value: `${Math.round(c.score * 100)}% sure${c.editionId ? ` · edition ${c.editionId}` : ''}` }))} />
    {:else}
      <EmptyState size="sm" title="No match to suggest" icon="search" level={3}>Nothing in the files names a book of {pending.author.name}; pick the book yourself.</EmptyState>
    {/if}
    <div class="pick">
      <EnumField label="Book" bind:value={unitId} help="Any book of {pending.author.name}, in either format."
        options={units.map((u) => ({ value: String(u.unitId), label: u.label }))} />
      <EnumField label="Edition" bind:value={editionId} help="Optional; links the files to one edition."
        options={[{ value: '', label: 'No particular edition' }, ...(unit?.editions ?? []).map((e) => ({
          value: String(e.id), label: [e.format ? formatLabel[e.format] : 'Print', e.isbn13, e.publisher, e.narrator].filter(Boolean).join(' · ') }))]} />
    </div>
    {#if order.length}
      <OrderedListEditor label="Files in part order" hint="Top is part 1. Drag a file, or focus its handle and move it with the arrow keys."
        items={parts} onchange={(next) => (order = next)} />
    {:else}
      <EmptyState size="sm" title="No files to import" icon="file-x" level={3}>The download holds no {pending.unit.format} files; remove it from the queue.</EmptyState>
    {/if}
    {#if refusal}<p class="err" role="alert">{refusal}</p>{/if}
  </div>
  {#snippet footer()}
    <Button onclick={() => { open = false; onclose?.(); }}>Cancel</Button>
    <Button variant="primary" icon="download" loading={saving} disabled={saving || !order.length} onclick={run}>Import {order.length > 1 ? `${order.length} parts` : ''}</Button>
  {/snippet}
</Drawer>

<style>
  .imp { display: grid; gap: var(--space-4); }
  .pick { display: grid; gap: var(--space-4); grid-template-columns: repeat(2, minmax(0, 1fr)); }
  @media (max-width: 40rem) { .pick { grid-template-columns: minmax(0, 1fr); } }
  .err { color: var(--tone-error-ink); }
</style>
