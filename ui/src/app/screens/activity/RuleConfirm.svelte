<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- The question before a rule goes live: what it does, how much per run, whether it can be undone. -->
<script lang="ts">
  import ConfirmDialog from '../../../lib/components/organisms/ConfirmDialog/ConfirmDialog.svelte';
  import type { RuleControls } from '../../rulecontrols.svelte';

  let { controls }: { controls: RuleControls } = $props();
  const copy = $derived(controls.confirmCopy);
</script>

{#if copy}
  <ConfirmDialog open title={copy.title} consequences={copy.body} undoable="You can switch it back at any time."
    confirmLabel={copy.confirm} cancelLabel={copy.cancel} variant="primary" onconfirm={controls.confirm} oncancel={controls.cancel} />
{/if}
