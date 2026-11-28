<!-- A shell block in the docs: the app's code viewer, without line numbers or download. -->
<script lang="ts">
  import CodeViewer, { type CodeLanguage } from '../../../ui/src/lib/components/molecules/CodeViewer/CodeViewer.svelte';
  let { code, label, filename = 'Shell', language = 'text' }: { code: string; label: string; filename?: string; language?: CodeLanguage } = $props();
</script>

<CodeViewer {code} {language} {filename} {label} lineNumbers={language !== 'text'} download={false} maxHeight="none" />
