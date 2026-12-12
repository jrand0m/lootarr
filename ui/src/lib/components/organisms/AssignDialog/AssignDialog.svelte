<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  AssignDialog: make one stuck download lootarr's. Shows why it is stuck, the kind to file it
  under (each kind names the client category it goes to; a kind in shadow mode says that the
  change is only recorded), what the release name says, and the library items to link it to:
  the ones the name names first, a library search for the rest, or "Leave it unlinked". A
  series opens its episodes with the covered ones ticked.

  The caller owns the data: it reloads `options` when the kind changes (`onkind`) or the search
  changes (`onsearch`, debounced here), and runs the assignment (`onsubmit`). An answer that
  needs the owner (an ambiguous match, an item the name does not name) shows inline with a
  "Link anyway" checkbox; a failure shows inline; nothing is changed until Assign is pressed
  again. An `assigned` answer closes nothing by itself: the caller closes and toasts.
  `allowUnlinked` off (adopting a download lootarr does not track) drops "Leave it unlinked":
  such a download must be linked to a library item.
-->
<script lang="ts" module>
  import type { AssignTarget } from '../../../assign/model';
  import type { MediaKind } from '../../../tokens';
  export interface AssignSubmit { kind: MediaKind; target: AssignTarget; confirm: boolean }
</script>

<script lang="ts">
  import Dialog from '../Dialog/Dialog.svelte';
  import Button from '../../atoms/Button/Button.svelte';
  import Checkbox from '../../atoms/Checkbox/Checkbox.svelte';
  import Skeleton from '../../atoms/Skeleton/Skeleton.svelte';
  import TextInput from '../../atoms/TextInput/TextInput.svelte';
  import Banner from '../../molecules/Banner/Banner.svelte';
  import SegmentedControl from '../../molecules/SegmentedControl/SegmentedControl.svelte';
  import AttentionLine from '../../molecules/AttentionLine/AttentionLine.svelte';
  import MatchCandidates, { candidateKey, linksOf } from '../../molecules/MatchCandidates/MatchCandidates.svelte';
  import { kindBlocked, kindNames, parsedLine, type AssignCandidate, type AssignOptions, type AssignResult } from '../../../assign/model';

  interface Props {
    open?: boolean;
    /** Options for the current kind and search; undefined while the first load runs. */
    options?: AssignOptions;
    /** A reload for another kind or search is running. */
    searching?: boolean;
    /** The options could not be loaded. */
    loadError?: string;
    onkind?: (kind: MediaKind) => void;
    onsearch?: (query: string) => void;
    onsubmit?: (s: AssignSubmit) => Promise<AssignResult>;
    onclose?: () => void;
    /** Off: renders in place (stories). */
    modal?: boolean;
    /** Search debounce in ms. */
    debounce?: number;
    /** Offer "Leave it unlinked" (off when adopting an untracked download). */
    allowUnlinked?: boolean;
  }
  let { open = $bindable(false), options: o, searching = false, loadError, onkind, onsearch, onsubmit, onclose, modal = true, debounce = 250, allowUnlinked = true }: Props = $props();

  let value = $state<string | null>(null);
  let units = $state<number[]>([]);
  let query = $state('');
  let confirm = $state(false);
  let busy = $state(false);
  let answer = $state<AssignResult | undefined>();
  let kept = $state<AssignCandidate | undefined>();
  let seenFor = '';
  let timer: ReturnType<typeof setTimeout> | undefined;

  // A newly opened download, or a new kind, starts from what the name names.
  $effect.pre(() => {
    const key = `${o?.downloader}:${o?.download}:${o?.title}:${o?.kind}`;
    if (!o || key === seenFor) return;
    seenFor = key;
    const exact = o.candidates.filter((c) => c.exact);
    value = exact.length === 1 ? candidateKey(exact[0]) : o.candidates.length || !allowUnlinked ? null : '';
    units = exact.length === 1 ? exact[0].links.map((l) => l.id) : [];
    query = '';
    confirm = false;
    answer = undefined;
    kept = exact.length === 1 ? exact[0] : undefined;
  });

  /** The picked candidate stays listed while a search shows others. */
  const shown = $derived.by(() => {
    const list = o?.candidates ?? [];
    return kept && !list.some((c) => candidateKey(c) === candidateKey(kept!)) ? [kept, ...list] : list;
  });
  const picked = $derived(shown.find((c) => candidateKey(c) === value));
  const choice = $derived(o?.kinds.find((k) => k.kind === o?.kind));
  const blocked = $derived(choice ? kindBlocked(choice) : undefined);
  const noEpisodes = $derived(!!picked?.units && units.length === 0);
  const ready = $derived(!!o && value !== null && !blocked && !noEpisodes && (answer?.status !== 'needs-confirmation' || confirm));
  const segments = $derived((o?.kinds ?? []).map((k) => ({ value: k.kind, label: kindNames[k.kind], disabled: !!kindBlocked(k) })));

  function pick(v: string, u: number[]) {
    value = v;
    units = u;
    kept = shown.find((c) => candidateKey(c) === v);
    answer = undefined;
    confirm = false;
  }
  function changeKind(k: string) {
    value = null;
    units = [];
    kept = undefined;
    answer = undefined;
    query = '';
    onkind?.(k as MediaKind);
  }
  function search(q: string) {
    clearTimeout(timer);
    timer = setTimeout(() => onsearch?.(q.trim()), debounce);
  }

  async function submit() {
    if (!o || !ready || !onsubmit) return;
    const target: AssignTarget = value === '' ? { id: o.download, unlinked: true } : { id: o.download, items: linksOf(picked, units) };
    busy = true;
    try {
      answer = await onsubmit({ kind: o.kind, target, confirm });
    } catch (e) {
      answer = { id: o.download, status: 'failed', links: [], message: e instanceof Error ? e.message : String(e) };
    } finally {
      busy = false;
    }
  }
</script>

<Dialog bind:open title="Assign download" description={o?.title} size="lg" {modal} onclose={() => onclose?.()}>
  {#if loadError && !o}
    <Banner tone="error" title="Couldn't load the choices">{loadError}</Banner>
  {:else if !o}
    <div aria-busy="true" class="load"><Skeleton shape="block" height="12rem" /></div>
  {:else}
    <div class="body">
      {#if o.attention}<p class="why"><AttentionLine attention={o.attention} title={o.title} /></p>{/if}

      <section class="part" aria-labelledby="as-kind">
        <h3 id="as-kind">Kind</h3>
        <SegmentedControl label="Kind" options={segments} value={o.kind} onchange={changeKind} />
        {#if blocked}
          <p class="note err">{blocked}</p>
        {:else if choice}
          <p class="note">Files it under <strong>“{choice.category}”</strong> in {o.downloader}{o.category && o.category !== choice.category ? ` (now “${o.category}”)` : ''}.</p>
          {#if choice.mode === 'shadow'}
            <Banner tone="info" icon="shadow">{kindNames[choice.kind]} {['movie', 'book'].includes(choice.kind) ? 'are' : 'is'} in shadow mode: lootarr records the change and sends nothing to the client.</Banner>
          {/if}
        {/if}
      </section>

      <section class="part" aria-labelledby="as-item">
        <h3 id="as-item">Library item</h3>
        <p class="note">The name says: <span class="parsed">{parsedLine(o.parsed)}</span></p>
        <TextInput type="search" icon="search" bind:value={query} placeholder="Search the library" aria-label="Search the library"
          oninput={() => search(query)} />
        <div class="cands" aria-busy={searching}>
          {#if !shown.length && !searching}
            <p class="note">{query ? `Nothing in the library matches “${query}”.` : allowUnlinked ? 'Nothing in the library matches the name. Search for it, or leave it unlinked.' : 'Nothing in the library matches the name. Search for it.'}</p>
          {/if}
          <MatchCandidates candidates={shown} value={value ?? '-'} {units} allowNone={allowUnlinked} onchange={pick} />
          {#if noEpisodes}<p class="note err">Pick at least one episode.</p>{/if}
        </div>
      </section>

      {#if answer && answer.status !== 'assigned'}
        <div aria-live="polite">
          {#if answer.status === 'needs-confirmation'}
            <Banner tone="warn" title="Needs your choice">
              {answer.message}
              {#snippet actions()}{#if value !== null}<Checkbox bind:checked={confirm} label="Link anyway" />{/if}{/snippet}
            </Banner>
          {:else}
            <Banner tone="error" title="Not assigned">{answer.message}</Banner>
          {/if}
        </div>
      {/if}
    </div>
  {/if}

  {#snippet actions()}
    <Button onclick={() => (open = false)}>Cancel</Button>
    <Button variant="primary" icon="link" loading={busy} disabled={!ready} onclick={submit}>Assign</Button>
  {/snippet}
</Dialog>

<style>
  .body { display: grid; gap: var(--space-4); min-width: 0; }
  .load { min-height: 12rem; }
  .why { max-width: none; }
  .part { display: grid; gap: var(--space-2); min-width: 0; }
  h3 { font-size: var(--text-sm); font-weight: var(--weight-semibold); color: var(--ink-muted); text-transform: none; }
  .note { font-size: var(--text-sm); color: var(--ink-muted); max-width: none; overflow-wrap: anywhere; }
  .note strong { color: var(--ink); font-weight: var(--weight-medium); }
  .err { color: var(--tone-error-ink); }
  .parsed { color: var(--ink); }
  .cands { display: grid; gap: var(--space-2); max-height: min(24rem, 45vh); overflow: auto; padding-inline-end: var(--space-1); }
  .cands[aria-busy='true'] { opacity: 0.6; }
</style>
