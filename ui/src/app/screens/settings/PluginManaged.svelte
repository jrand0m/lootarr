<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  "Managed by plugin <name>" in a format or profile editor, with Detach: the object becomes the
  owner's in place (same key, items keep it) and the plugin stops maintaining it.
-->
<script lang="ts">
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import type { PluginOrigin } from '../../api/types';

  interface Props {
    plugin: PluginOrigin;
    /** "format" or "profile" for the wording. */
    noun: string;
    name: string;
    /** Resolves with a refusal message, or nothing when detached. */
    ondetach?: () => Promise<string | void>;
  }
  let { plugin, noun, name, ondetach }: Props = $props();
  let asking = $state(false);
  let busy = $state(false);
  let error = $state<string>();

  async function detach() {
    if (!ondetach) return;
    busy = true;
    try {
      error = (await ondetach()) || undefined;
      asking = false;
    } finally {
      busy = false;
    }
  }
</script>

<Banner preset="managed" title="Managed by plugin {plugin.name}">
  The plugin keeps this {noun} up to date, so it is read-only here. Detach it to change it yourself.
  {#snippet actions()}{#if ondetach}<Button size="sm" icon="unlock" onclick={() => (asking = true)}>Detach</Button>{/if}{/snippet}
</Banner>
{#if error}<Banner tone="error" title="Not detached">{error}</Banner>{/if}
<ConfirmDialog open={asking} title="Detach {name}?" confirmLabel="Detach" variant="primary" loading={busy}
  consequences={[`It stays as it is, with the same key; series and movies keep using it.`, `${plugin.name} stops maintaining it and you can edit it.`,
    `You can re-attach it on the plugin's page; that shows the changes first.`]}
  undoable="Re-attach it on the plugin's page to undo this."
  onconfirm={() => void detach()} oncancel={() => (asking = false)} />
