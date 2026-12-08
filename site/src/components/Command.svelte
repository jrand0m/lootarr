<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- A shell block in the docs: the app's code viewer, without line numbers or download. -->
<script lang="ts">
  import CodeViewer, { type CodeLanguage } from '../../../ui/src/lib/components/molecules/CodeViewer/CodeViewer.svelte';
  let { code, label, filename = 'Shell', language = 'text' }: { code: string; label: string; filename?: string; language?: CodeLanguage } = $props();
</script>

<CodeViewer {code} {language} {filename} {label} lineNumbers={language !== 'text'} download={false} maxHeight="none" />
