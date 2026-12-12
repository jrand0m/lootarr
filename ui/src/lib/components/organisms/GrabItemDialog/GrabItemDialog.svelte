<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  GrabItemDialog: grabs a free-search release for a library item. The owner picks the item
  (the one the release title names comes chosen), sees what automation decides for that item, then
  grabs: an accepted release at once, a rejected one "anyway" with every overridden reason named
  (and a confirmation for blocklist and permanent rules); a failed safety rule offers no grab.

    <GrabItemDialog bind:open release={row.release} {search} initial={first} {decide} {ongrab} focus="grab" />
-->
<script lang="ts" module>
  import type { Decision, DecisionReason } from '../DecisionPanel/DecisionPanel.svelte';

  /** What the server answered for an item: its decision, or why there is none. */
  export type DialogAnswer = { decision: Decision } | { error: string; expired?: boolean };
</script>

<script lang="ts">
  import { tick } from 'svelte';
  import Dialog from '../Dialog/Dialog.svelte';
  import ConfirmDialog from '../ConfirmDialog/ConfirmDialog.svelte';
  import DecisionPanel, { overrideLevel } from '../DecisionPanel/DecisionPanel.svelte';
  import AsyncPicker, { type PickerOption, type PickerSearch } from '../../molecules/AsyncPicker/AsyncPicker.svelte';
  import ErrorState from '../../molecules/ErrorState/ErrorState.svelte';
  import Field from '../../molecules/Field/Field.svelte';
  import Banner from '../../molecules/Banner/Banner.svelte';
  import Button from '../../atoms/Button/Button.svelte';
  import Icon from '../../atoms/Icon/Icon.svelte';
  import Link from '../../atoms/Link/Link.svelte';
  import Skeleton from '../../atoms/Skeleton/Skeleton.svelte';

  interface Props {
    open?: boolean;
    release: { title: string };
    /** Library items for the picker. */
    search: PickerSearch;
    /** The item chosen on open: the first the release title names. */
    initial?: PickerOption;
    decide: (item: PickerOption) => Promise<DialogAnswer>;
    ongrab: (item: PickerOption, overridden: DecisionReason[]) => void | Promise<void>;
    /** What gets focus once the decision is in: the Grab button or the reasons. */
    focus?: 'grab' | 'reasons';
    /** The kind is in shadow mode: the grab is recorded, not sent. */
    shadow?: boolean;
    /** Why this release has no grab from Search (books today). */
    unsupported?: string;
    /** Where to add a missing item. */
    addHref?: string;
    /** Runs the search again (the results expired). */
    onresearch?: () => void;
    onclose?: () => void;
    grabbing?: boolean;
    /** Fixed "now" (ms) for stories and tests. */
    now?: number;
    /** Off: renders open in place (stories and docs). */
    modal?: boolean;
  }
  let {
    open = $bindable(false), release, search, initial, decide, ongrab, focus, shadow = false, unsupported, addHref, onresearch, onclose,
    grabbing = false, now, modal = true,
  }: Props = $props();

  // svelte-ignore state_referenced_locally
  let picked = $state<PickerOption[]>(initial ? [initial] : []);
  let answer = $state<DialogAnswer | undefined>();
  let loading = $state(false);
  let confirming = $state(false);
  let body = $state<HTMLElement>();
  let asked = 0;

  const item = $derived(picked[0]);
  const decision = $derived(answer && 'decision' in answer ? answer.decision : undefined);
  const level = $derived(decision && decision.verdict === 'reject' ? overrideLevel(decision.reasons) : undefined);
  const overridden = $derived(decision && decision.verdict === 'reject' ? decision.reasons : []);
  const label = $derived(shadow ? 'Would grab' : level ? (level === 'confirm' ? 'Grab anyway…' : 'Grab anyway') : 'Grab');

  $effect(() => {
    if (open && item && !unsupported) void ask(item);
    else answer = undefined;
  });

  async function ask(it: PickerOption) {
    const n = ++asked;
    loading = true;
    const got = await decide(it).catch((e: unknown) => ({ error: e instanceof Error ? e.message : String(e) }));
    if (n !== asked) return;
    answer = got;
    loading = false;
    await tick();
    if (focus === 'reasons') body?.querySelector<HTMLElement>('details.reasons summary')?.focus();
    else if (focus === 'grab') body?.ownerDocument.querySelector<HTMLElement>('[data-grab]')?.focus();
  }

  function grab() {
    if (!item) return;
    if (level === 'confirm') confirming = true;
    else void ongrab(item, overridden);
  }
</script>

<Dialog bind:open title="Grab for a library item" description={release.title} size="lg" {onclose} {modal}>
  <div class="body" bind:this={body}>
    {#if unsupported}
      <Banner tone="info" icon="info">{unsupported}</Banner>
    {:else}
      <Field label="Library item">
        {#snippet children(f)}
          <AsyncPicker {search} bind:value={picked} noun="items" placeholder="Search the library" id={f.id} describedby={f.describedby} />
        {/snippet}
      </Field>
      {#if addHref}<p class="add">Not in the library yet? <Link href={addHref}>Add to library</Link></p>{/if}

      {#if loading}
        <Skeleton lines={4} />
      {:else if answer && 'error' in answer}
        <ErrorState title={answer.expired ? 'The search results expired' : 'Couldn’t decide this release'} size="sm" level={3}>
          {answer.expired ? 'Run the search again to grab this release.' : answer.error}
        </ErrorState>
        {#if answer.expired && onresearch}<Button icon="refresh" onclick={onresearch}>Search again</Button>{/if}
      {:else if decision}
        <DecisionPanel {decision} {now} expanded={focus === 'reasons'} />
        {#if level === 'never'}
          <p class="never"><Icon name="lock" size="sm" />A safety rule failed, so this release can’t be grabbed.</p>
        {:else if overridden.length}
          <div class="overrides">
            <p>Grabbing it overrides:</p>
            <ul>{#each overridden as r, i (i)}<li>{r.message}</li>{/each}</ul>
          </div>
        {/if}
        {#if shadow}<p class="shadow">Shadow mode: lootarr records the grab in History and sends nothing.</p>{/if}
      {/if}
    {/if}
  </div>
  {#snippet actions()}
    <Button variant="ghost" onclick={() => (open = false)}>Cancel</Button>
    {#if level !== 'never'}
      <Button variant="primary" icon="download" data-grab disabled={!decision || loading} loading={grabbing} onclick={grab}>{label}</Button>
    {/if}
  {/snippet}
</Dialog>

{#if item && decision && level === 'confirm'}
  <ConfirmDialog
    bind:open={confirming} title="Grab {decision.release.title} anyway?" variant="primary" confirmLabel="Grab anyway"
    consequences={['Manually overrides the rejection; automation would skip this release', ...overridden.map((r) => `Overrides: ${r.message}`), 'Records the override in History']}
    undoable="You can remove the download from the queue at any time."
    onconfirm={() => { confirming = false; void ongrab(item, overridden); }}
  />
{/if}

<style>
  .body { display: grid; gap: var(--space-3); min-width: 0; }
  .add, .shadow { margin: 0; color: var(--ink-muted); font-size: var(--text-sm); }
  .never { display: flex; align-items: center; gap: var(--space-2); margin: 0; color: var(--ink-muted); }
  .overrides { font-size: var(--text-sm); }
  .overrides p { margin: 0 0 var(--space-1); }
  .overrides ul { margin: 0; padding-inline-start: var(--space-5); }
</style>
