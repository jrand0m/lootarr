<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- The steps of one setup path: numbered, each with its commands, clicks and a note. -->
<script lang="ts">
  import CodeViewer from '../../../ui/src/lib/components/molecules/CodeViewer/CodeViewer.svelte';
  import type { Variant } from '../lib/setup';
  import { href } from '../lib/paths';

  let { variant, details = true }: { variant: Variant; details?: boolean } = $props();
</script>

<div class="path">
  <p class="summary">{variant.summary} <span class="needs">Needs: {variant.needs}</span></p>
  <ol class="steps">
    {#each variant.steps as step, i (i)}
      <li>
        <p class="title">{step.title}</p>
        {#if step.clicks}
          <ol class="clicks">{#each step.clicks as c (c)}<li>{c}</li>{/each}</ol>
        {/if}
        {#if step.code}
          <CodeViewer code={step.code} language={step.lang ?? 'text'} filename={step.filename ?? 'Shell'}
            label="{step.title}: commands" lineNumbers={step.lang === 'yaml'} download={step.lang === 'yaml'}
            maxHeight={step.lang === 'yaml' ? '22rem' : 'none'} wrap={false} />
        {/if}
        {#if step.note}<p class="note">{step.note}</p>{/if}
      </li>
    {/each}
    <li class="done">
      <p class="title">Open <code>{variant.open}</code></p>
      <p class="note">Choose the admin password, and you are in. <a href={href('/docs/first-run/')}>What happens on first run</a></p>
    </li>
  </ol>
  {#if details}
    <dl class="facts">
      <div><dt>Data</dt><dd>{variant.data}</dd></div>
      <div><dt>Upgrade</dt><dd>{variant.upgrade}</dd></div>
    </dl>
  {/if}
</div>

<style>
  .path { display: grid; gap: var(--space-5); min-width: 0; }
  .summary { color: var(--ink-muted); }
  .needs { display: block; margin-top: var(--space-1); font-size: var(--text-md); color: var(--ink-subtle); }
  .steps { display: grid; gap: var(--space-6); padding: 0; list-style: none; counter-reset: step; }
  .steps > li { position: relative; display: grid; gap: var(--space-2); min-width: 0; padding-left: var(--space-10); counter-increment: step; }
  .steps > li::before {
    content: counter(step); position: absolute; left: 0; top: 0;
    display: grid; place-items: center; width: 1.75rem; height: 1.75rem;
    font-size: var(--text-sm); font-weight: var(--weight-semibold); font-variant-numeric: tabular-nums;
    color: var(--accent-ink); background: var(--accent-tint); border: var(--border-w) solid var(--accent); border-radius: var(--radius-sm);
  }
  .steps > li.done::before { content: '✓'; color: var(--tone-ok-ink); background: var(--tone-ok-tint); border-color: var(--tone-ok-line); }
  .title { min-height: 1.75rem; display: flex; align-items: center; font-weight: var(--weight-semibold); }
  .title code { margin-left: 0.35em; font-size: 0.95em; }
  .clicks { display: grid; gap: var(--space-1-5); padding-left: var(--space-5); color: var(--ink); }
  .note { font-size: var(--text-md); color: var(--ink-muted); max-width: var(--measure); }
  .facts { display: grid; gap: var(--space-3); padding: var(--space-4); background: var(--surface-raised); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); }
  .facts div { display: grid; gap: var(--space-0-5); }
  @media (width >= 48rem) { .facts div { grid-template-columns: 6rem 1fr; gap: var(--space-4); } }
  dt { font-size: var(--text-sm); font-weight: var(--weight-semibold); color: var(--ink-muted); }
  dd { margin: 0; font-size: var(--text-md); overflow-wrap: anywhere; }
  @media (width < 48rem) { .steps > li { padding-left: 0; padding-top: var(--space-8); } }
</style>
