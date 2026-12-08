<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  A profile provider on its module page: its settings (read-only with the lock when the config
  file sets them), Preview showing the plan with what each change does, the summary, warnings and
  "Show what this allows", Save applying exactly that plan (a changed plan comes back for review),
  the changes waiting after an update with Apply, the adoption list for look-alike formats and
  profiles the owner already has, and the detached or left-behind objects with Re-attach.
-->
<script lang="ts">
  import { untrack } from 'svelte';
  import Button from '../../../../lib/components/atoms/Button/Button.svelte';
  import Banner from '../../../../lib/components/molecules/Banner/Banner.svelte';
  import SegmentedControl from '../../../../lib/components/molecules/SegmentedControl/SegmentedControl.svelte';
  import PluginSettingsForm from '../../../../lib/components/organisms/PluginSettingsForm/PluginSettingsForm.svelte';
  import ConfirmDialog from '../../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import DataTable, { type Column } from '../../../../lib/components/organisms/DataTable/DataTable.svelte';
  import Drawer from '../../../../lib/components/organisms/Drawer/Drawer.svelte';
  import { loadPlanDiff } from '../../../../lib/components/organisms';
  import type { FieldMeta } from '../../../../lib/forms/schema';
  import type { AdoptionCandidate, ProviderDetail, ProviderPreview } from '../../../api/types';
  import { adoptChoices, adoptSegments, candidateKey, matchLabel, planGroups, replaceLines, type AdoptAction } from './provider-panel';

  interface Props {
    detail: ProviderDetail;
    onpreview: (settings: Record<string, unknown>) => Promise<ProviderPreview>;
    /** Resolves with a new preview when the plan changed since the one shown. */
    onsave: (req: { settings: Record<string, unknown>; applyUpdates: string; planId: string; choices: ReturnType<typeof adoptChoices> }) => Promise<ProviderPreview | void>;
    onapply: (planId: string) => Promise<ProviderPreview | void>;
    onreattach: (keys: string[]) => Promise<ProviderPreview>;
    /** A preview already on screen (stories). */
    initialPreview?: ProviderPreview;
  }
  let { detail, onpreview, onsave, onapply, onreattach, initialPreview }: Props = $props();

  const locked = $derived(detail.settingsOrigin === 'config');
  const meta = $derived<Record<string, FieldMeta>>(locked
    ? Object.fromEntries(detail.schema.fields.map((f) => [f.key, { managed: detail.managed?.key ? `${detail.managed.key}.${f.key}` : true }])) : {});
  // svelte-ignore state_referenced_locally
  let settings = $state<Record<string, unknown>>({ ...detail.settings });
  // svelte-ignore state_referenced_locally
  let applyUpdates = $state<string>(detail.applyUpdates);
  // svelte-ignore state_referenced_locally
  let preview = $state<ProviderPreview | undefined>(initialPreview);
  let reattach = $state<ProviderPreview>();
  let changed = $state(false);
  let busy = $state(false);
  let error = $state<string>();
  let explain = $state(false);
  let confirming = $state(false);
  let chosen = $state<Record<string, AdoptAction>>({});

  async function run<T>(fn: () => Promise<T>): Promise<T | undefined> {
    busy = true;
    error = undefined;
    try {
      return await fn();
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
      return undefined;
    } finally {
      busy = false;
    }
  }

  async function doPreview() {
    const p = await run(() => onpreview(settings));
    if (p) { preview = p; changed = false; chosen = {}; }
  }

  function save() {
    if (!preview) return;
    if (replaceLines(preview.plan.adoption ?? [], chosen).length) confirming = true;
    else void commit();
  }

  async function commit() {
    confirming = false;
    if (!preview) return;
    const req = { settings, applyUpdates, planId: preview.planId, choices: adoptChoices(preview.plan.adoption ?? [], chosen) };
    const again = await run(() => onsave(req));
    if (again) { preview = again; changed = true; } else if (!error) preview = undefined;
  }

  async function applyPending(planId: string) {
    const again = await run(() => onapply(planId));
    if (again) { reattach = again; changed = true; } else if (!error) reattach = undefined;
  }

  async function doReattach(keys: string[]) {
    const p = await run(() => onreattach(keys));
    if (p) reattach = p;
  }

  const columns: Column<AdoptionCandidate>[] = [
    { id: 'target', label: 'You have', value: (c) => c.targetName, phone: 'title' },
    { id: 'declared', label: 'Looks like', value: (c) => c.name, phone: 'meta' },
    { id: 'match', label: 'Why', width: '8rem', value: (c) => matchLabel(c), phone: 'hidden' },
    { id: 'choice', label: 'Choice', width: '15rem', value: () => '', phone: 'trailing' },
  ];
</script>

{#snippet adoptionCell(c: AdoptionCandidate, col: Column<AdoptionCandidate>)}
  {#if col.id === 'choice'}
    <SegmentedControl label="What to do with {c.targetName}" size="sm" options={adoptSegments(c)} value={chosen[candidateKey(c)] ?? 'keep'}
      onchange={(v) => (chosen = { ...chosen, [candidateKey(c)]: v as AdoptAction })} />
  {:else}{col.value?.(c)}{/if}
{/snippet}

<div class="panel">
  {#if detail.state === 'error' && detail.error}
    <Banner tone="error" icon="alert-octagon" title="The last update failed; nothing changed">{detail.error}</Banner>
  {/if}
  {#if error}<Banner tone="error" icon="alert-octagon" title="Not done">{error}</Banner>{/if}

  {#if detail.pending}
    <section class="block" aria-labelledby="pp-waiting">
      <h2 id="pp-waiting">{detail.waiting} {detail.waiting === 1 ? 'change' : 'changes'} waiting</h2>
      <p class="help">A plugin or lootarr update changed what {detail.name} would create. Nothing changes until you apply it.</p>
      {#await loadPlanDiff() then PlanDiff}
        <PlanDiff groups={planGroups(detail.pending)} label="Changes waiting" {busy} onconfirm={() => void applyPending(detail.pending!.planId)} />
      {/await}
    </section>
  {/if}

  <section class="block" aria-labelledby="pp-settings">
    <h2 id="pp-settings">Settings</h2>
    <PluginSettingsForm schema={detail.schema} values={untrack(() => settings)} {meta} label="{detail.name} settings" readonly={locked} managedBanner={locked}
      onvalues={(v) => (settings = v)} />
    <SegmentedControl label="After a plugin or lootarr update" value={applyUpdates}
      options={[{ value: 'ask', label: 'Ask me first' }, { value: 'auto', label: 'Apply new and changed' }]}
      onchange={(v) => (applyUpdates = v)} />
    <div class="row"><Button icon="eye" loading={busy && !preview} onclick={() => void doPreview()}>Preview</Button></div>
  </section>

  {#if preview}
    <section class="block" aria-labelledby="pp-preview">
      <h2 id="pp-preview">What saving does</h2>
      {#if changed}<Banner tone="warn" icon="refresh" title="The plan changed">It differs from the preview you saw. Check it again, then save.</Banner>{/if}
      <ul class="summary">{#each preview.summary as line, i (i)}<li>{line}</li>{/each}</ul>
      {#each preview.warnings as w, i (i)}<Banner tone="warn" icon="alert-triangle" title={w.text} />{/each}
      {#await loadPlanDiff() then PlanDiff}<PlanDiff groups={planGroups(preview.plan)} label="Plan" />{/await}
      {#if preview.plan.adoption?.length}
        <h3>You already have look-alikes</h3>
        <p class="help">Keep leaves yours untouched; Adopt lets the plugin maintain yours (same key and items, content updated as shown); Replace moves the items to the new profile and leaves yours as it is.</p>
        <DataTable rows={preview.plan.adoption} {columns} rowKey={candidateKey} label="Look-alike formats and profiles" noun="match" cell={adoptionCell} height="auto" />
      {/if}
      <div class="row">
        <Button variant="ghost" icon="info" onclick={() => (explain = true)}>Show what this allows</Button>
        {#if !locked}<Button variant="primary" loading={busy} onclick={save}>Save</Button>{/if}
      </div>
    </section>
  {/if}

  {#if reattach}
    <section class="block" aria-labelledby="pp-reattach">
      <h2 id="pp-reattach">Re-attach</h2>
      {#await loadPlanDiff() then PlanDiff}
        <PlanDiff groups={planGroups(reattach.plan)} label="Re-attach plan" {busy} onconfirm={() => void applyPending(reattach!.planId)} oncancel={() => (reattach = undefined)} />
      {/await}
    </section>
  {/if}

  {#if detail.detached.length || detail.reattachable.length}
    <section class="block" aria-labelledby="pp-detached">
      <h2 id="pp-detached">Not maintained</h2>
      {#if detail.reattachable.length}
        <p class="help">Left as yours when the plugin was uninstalled.</p>
        <div class="row"><Button onclick={() => void doReattach(detail.reattachable)}>Re-attach {detail.reattachable.length} {detail.reattachable.length === 1 ? 'item' : 'items'}</Button></div>
      {/if}
      {#if detail.detached.length}
        <ul class="detached">
          {#each detail.detached as key (key)}
            <li><span class="mono">{key}</span> <span class="muted">detached, not maintained</span>
              <Button size="sm" variant="ghost" onclick={() => void doReattach([key])}>Re-attach</Button></li>
          {/each}
        </ul>
      {/if}
    </section>
  {/if}
</div>

<Drawer open={explain} title="What this allows" subtitle={preview?.dataVersion ? `Data ${preview.dataVersion}` : undefined} onclose={() => (explain = false)}>
  {#each preview?.explain ?? [] as sec, i (i)}
    <section class="sec"><h3>{sec.title}</h3><ul>{#each sec.lines as line, j (j)}<li>{line}</li>{/each}</ul></section>
  {/each}
</Drawer>

<ConfirmDialog open={confirming} title="Move items to the new profiles?" confirmLabel="Save and move" variant="primary" loading={busy}
  consequences={replaceLines(preview?.plan.adoption ?? [], chosen)} undoable="You can move them back by editing each series or movie."
  onconfirm={() => void commit()} oncancel={() => (confirming = false)} />

<style>
  .panel { display: grid; gap: var(--space-6); min-width: 0; }
  .block { display: grid; gap: var(--space-3); min-width: 0; }
  h2 { font-size: var(--text-lg); margin-top: var(--space-2); }
  h3 { font-size: var(--text-md); font-weight: var(--weight-semibold); }
  .help, .muted { color: var(--ink-muted); font-size: var(--text-md); max-width: var(--measure); }
  .row { display: flex; gap: var(--space-2); flex-wrap: wrap; }
  .summary, .detached { margin: 0; padding-left: var(--space-4); display: grid; gap: var(--space-1-5); }
  .mono { font-family: var(--font-mono); font-size: var(--text-sm); }
  .sec ul { margin: 0 0 var(--space-4); padding-left: var(--space-4); }
</style>
