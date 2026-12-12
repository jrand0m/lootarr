<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  BulkAssignDialog: assign several stuck downloads to one kind. Choosing the kind runs a dry run
  (`onpreview`) that lists, per download, what would happen: the match it would be linked to,
  "no library item, re-filed only", a choice it needs, or why it cannot be assigned. Assign
  (`onapply`) runs the same request for real and lists the outcome; a download that needs a
  choice offers "Review", which hands it to the single AssignDialog (`onreview`). Nothing is
  linked by guesswork: ambiguous matches are never assigned here. Errors show inline.
-->
<script lang="ts">
  import Dialog from '../Dialog/Dialog.svelte';
  import Button from '../../atoms/Button/Button.svelte';
  import Icon from '../../atoms/Icon/Icon.svelte';
  import Skeleton from '../../atoms/Skeleton/Skeleton.svelte';
  import Banner from '../../molecules/Banner/Banner.svelte';
  import SegmentedControl from '../../molecules/SegmentedControl/SegmentedControl.svelte';
  import { kindBlocked, kindNames, toneOf, type AssignResult, type AssignStatus, type KindChoice } from '../../../assign/model';
  import type { MediaKind } from '../../../tokens';
  import type { IconName } from '../../atoms/Icon/icons';

  interface Props {
    open?: boolean;
    downloads: { id: number; title: string }[];
    kinds: KindChoice[];
    kind?: MediaKind;
    onpreview?: (kind: MediaKind) => Promise<AssignResult[]>;
    onapply?: (kind: MediaKind) => Promise<AssignResult[]>;
    onreview?: (id: number) => void;
    onclose?: () => void;
    modal?: boolean;
  }
  let { open = $bindable(false), downloads, kinds, kind = $bindable('movie'), onpreview, onapply, onreview, onclose, modal = true }: Props = $props();

  let rows = $state<AssignResult[] | undefined>();
  let applied = $state(false);
  let busy = $state(false);
  let error = $state('');
  let asked = '';

  const choice = $derived(kinds.find((k) => k.kind === kind));
  const blocked = $derived(choice ? kindBlocked(choice) : undefined);
  const segments = $derived(kinds.map((k) => ({ value: k.kind, label: kindNames[k.kind], disabled: !!kindBlocked(k) })));
  const planned = $derived(rows?.filter((r) => r.status === 'planned').length ?? 0);
  const byId = $derived(new Map((rows ?? []).map((r) => [r.id, r])));
  const icons: Record<AssignStatus, IconName> = { assigned: 'check-circle', planned: 'arrow-right', 'needs-confirmation': 'help-circle', failed: 'x-circle' };

  async function run(fn: ((k: MediaKind) => Promise<AssignResult[]>) | undefined, real: boolean) {
    if (!fn) return;
    busy = true;
    error = '';
    try {
      rows = await fn(kind);
      applied = real;
    } catch (e) {
      error = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  // Preview when opened and whenever the kind changes.
  $effect(() => {
    const key = `${open}:${kind}:${downloads.map((d) => d.id).join(',')}`;
    if (!open || key === asked || blocked) return;
    asked = key;
    rows = undefined;
    applied = false;
    void run(onpreview, false);
  });
</script>

<Dialog bind:open title="Assign {downloads.length} downloads" description="Files each under the kind's category and links it to what its name names." size="lg" {modal} onclose={() => onclose?.()}>
  <div class="body">
    <SegmentedControl label="Kind" options={segments} bind:value={kind} />
    {#if blocked}
      <p class="note err">{blocked}</p>
    {:else if choice}
      <p class="note">Files them under <strong>“{choice.category}”</strong>{choice.mode === 'shadow' ? `; ${kindNames[choice.kind]} in shadow mode: the change is only recorded` : ''}.</p>
    {/if}
    {#if error}<Banner tone="error" title={applied ? 'Not assigned' : "Couldn't preview"}>{error}</Banner>{/if}
    {#if !rows && busy}
      <div aria-busy="true"><Skeleton shape="block" height="8rem" /></div>
    {:else if rows}
      <ul class="list" aria-label={applied ? 'Outcome' : 'Preview'}>
        {#each downloads as d (d.id)}
          {@const r = byId.get(d.id)}
          <li class="row">
            <span class="name" title={d.title}>{d.title}</span>
            {#if r}
              <span class={['out', toneOf(r.status)]}><Icon name={icons[r.status]} size="sm" /><span>{r.message}</span></span>
              {#if r.status === 'needs-confirmation' && onreview}
                <Button size="sm" variant="ghost" aria-label="Review {d.title}" onclick={() => onreview(d.id)}>Review</Button>
              {/if}
            {/if}
          </li>
        {/each}
      </ul>
    {/if}
  </div>
  {#snippet actions()}
    <Button onclick={() => (open = false)}>{applied ? 'Done' : 'Cancel'}</Button>
    {#if !applied}
      <Button variant="primary" icon="link" loading={busy && !!rows} disabled={!planned || !!blocked} onclick={() => run(onapply, true)}>Assign {planned}</Button>
    {/if}
  {/snippet}
</Dialog>

<style>
  .body { display: grid; gap: var(--space-3); min-width: 0; }
  .note { font-size: var(--text-sm); color: var(--ink-muted); max-width: none; }
  .note strong { color: var(--ink); font-weight: var(--weight-medium); }
  .err { color: var(--tone-error-ink); }
  .list { display: grid; gap: 0; list-style: none; padding: 0; margin: 0; max-height: min(26rem, 50vh); overflow: auto; border: var(--border-w) solid var(--line); border-radius: var(--radius-md); }
  .row { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.2fr) auto; align-items: center; gap: var(--space-1) var(--space-3); padding: var(--space-2) var(--space-3); min-width: 0; }
  .row + .row { border-top: var(--border-w) solid var(--line); }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: var(--text-sm); }
  .out { display: inline-flex; align-items: flex-start; gap: var(--space-1); font-size: var(--text-sm); min-width: 0; overflow-wrap: anywhere; }
  .ok { color: var(--ink); }
  .warn { color: var(--tone-warn-ink); }
  .error { color: var(--tone-error-ink); }
  @media (width < 48rem) {
    .row { grid-template-columns: minmax(0, 1fr) auto; }
    .out { grid-column: 1 / -1; grid-row: 2; }
  }
</style>
