<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Add or edit one download client, connection or metadata provider: the plugin choice (add),
  the form generated from the plugin's settings, the connection test the server runs before it
  saves an enabled object, and "Save anyway" when that test fails. A config row opens read-only.
-->
<script lang="ts">
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import CheckResults from '../../../lib/components/molecules/CheckResults/CheckResults.svelte';
  import EnumField from '../../../lib/components/molecules/EnumField/EnumField.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import Dialog from '../../../lib/components/organisms/Dialog/Dialog.svelte';
  import SchemaForm from '../../../lib/components/organisms/SchemaForm/SchemaForm.svelte';
  import type { FormValues } from '../../../lib/forms/schema';
  import type { IntegrationInput, IntegrationRow, IntegrationSection, IntegrationTest, PluginManifest } from '../../api/types';
  import { suggestKey, testChecks } from './indexers';
  import { addSchema, afterSave, anyway, editView, pluginChoices, toEdit, toInput, type Refusal, type SaveStep } from './integrations';

  interface Props {
    open: boolean;
    section: IntegrationSection;
    /** What the section calls one object: "download client". */
    noun: string;
    manifests: PluginManifest[];
    /** The section's rows, for a free key. */
    rows: IntegrationRow[];
    /** The row to edit; absent to add one. */
    row?: IntegrationRow;
    /** Creates (no row) or changes the row; resolves with the refusal when the server says no. */
    onsave: (input: IntegrationInput) => Promise<Refusal | void>;
    onclose: () => void;
    /** Story states: the plugin chosen and the step shown. */
    initialPlugin?: string;
    initialStep?: SaveStep;
  }
  let { open, section, noun, manifests, rows, row, onsave, onclose, initialPlugin, initialStep }: Props = $props();

  // svelte-ignore state_referenced_locally
  let plugin = $state(initialPlugin ?? '');
  // svelte-ignore state_referenced_locally
  let step = $state<SaveStep>(initialStep ?? { step: 'form' });
  let busy = $state(false);

  const choices = $derived(pluginChoices(manifests, section));
  const manifest = $derived(manifests.find((m) => m.id === (row?.plugin ?? plugin)));
  const locked = $derived(row?.source === 'config');
  const form = $derived.by(() => {
    if (!manifest) return undefined;
    if (row) return editView(row, manifest);
    const schema = addSchema(manifest, section);
    schema.fields[0].placeholder = suggestKey(manifest.name, rows.map((r) => r.key));
    return { schema, values: {} as FormValues, meta: {} };
  });
  const shownTest = $derived<IntegrationTest | undefined>(step.step === 'form' ? step.test : undefined);

  // The dialog closes itself first, so focus goes back to what opened it; its close calls `closed`.
  // Callers mount the editor open and unmount it on close.
  // svelte-ignore state_referenced_locally
  let shown = $state(open);
  const close = () => { shown = false; };

  function closed() {
    step = { step: 'form' };
    plugin = '';
    onclose();
  }

  /** Sends one request and moves to the step its answer leads to; field messages go back to the form. */
  async function send(input: IntegrationInput): Promise<Record<string, string> | void> {
    const r = await onsave(input);
    step = afterSave(input, r);
    if (step.step === 'done') return close();
    if (step.step === 'confirm') throw new Error(`Not saved: the test failed. ${step.test.message}`);
    if (r?.fields && Object.keys(r.fields).length) return r.fields;
    if (r?.message) throw new Error(r.message);
  }

  const save = (v: FormValues) => send(row ? toEdit(v) : toInput(plugin, v));

  async function confirmAnyway() {
    if (step.step !== 'confirm') return;
    busy = true;
    try {
      await send(anyway(step.input)).catch(() => {});
    } finally {
      busy = false;
    }
  }
</script>

<Dialog bind:open={shown} title={row ? row.name : `Add ${noun}`} size="lg" onclose={closed}
  description={row ? `${row.pluginName} · ${locked ? 'from the config file' : 'added here'}` : `Pick the kind of ${noun}, then fill in its settings. lootarr tests it before saving.`}>
  <div class="editor">
    {#if !row}
      <EnumField label="Type" bind:value={plugin} options={choices} placeholder="Choose a type" required />
    {/if}
    {#if row && locked}
      <Banner preset="managed" title="Managed by config">Change <code>{row.section}.{row.key}</code> in the config file; lootarr picks up the change.</Banner>
    {/if}
    {#if row?.shadowed}
      <Banner tone="info" title="A copy saved here waits">The config file defines this key too, so its entry runs. Remove the entry from the file and the copy saved here comes back.</Banner>
    {/if}
    {#if form && manifest}
      {#key `${row?.key ?? ''}/${manifest.id}`}
        <SchemaForm schema={form.schema} values={form.values} meta={form.meta} label="{manifest.name} settings" readonly={locked}
          managedBanner={false} saveLabel={row ? 'Test and save' : `Test and add`} onsave={save} oncancel={close} />
      {/key}
    {:else if row}
      <Banner tone="warn" title="The plugin {row.plugin} is not in this build">lootarr ignores this {noun} until a build with that plugin runs.</Banner>
    {/if}
    {#if shownTest}<CheckResults title="Test" checks={testChecks(shownTest)} keepOrder />{/if}
  </div>
</Dialog>

<ConfirmDialog open={step.step === 'confirm'} title="Save although the test failed?" confirmLabel="Save anyway" variant="primary" loading={busy}
  consequences={[step.step === 'confirm' ? `The test said: ${step.test.message}.` : '', `lootarr keeps the ${noun} and shows it as failing until it connects.`]}
  undoable="You can change or delete it later." onconfirm={() => void confirmAnyway()} oncancel={() => (step = { step: 'form', test: step.step === 'confirm' ? step.test : undefined })} />

<style>
  .editor { display: grid; gap: var(--space-4); min-width: 0; }
  code { font-family: var(--font-mono); font-size: var(--text-sm); overflow-wrap: anywhere; }
</style>
