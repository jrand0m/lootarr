<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Wanted › Cutoff unmet: the cells every kind shares (quality step, last searched, last result). -->
<script lang="ts" module>
  /** Column ids this cell renders. */
  export const cutoffCells = new Set(['quality', 'searched', 'result']);
</script>

<script lang="ts">
  import QualityStep from '../../../lib/components/molecules/QualityStep/QualityStep.svelte';
  import Timestamp from '../../../lib/components/atoms/Timestamp/Timestamp.svelte';
  import type { CutoffFields } from '../../api/types';
  import { lastResultText } from '../../wanted';

  interface Props {
    row: CutoffFields;
    column: string;
    /** Quality id → display name. */
    names: (id: string) => string;
  }
  let { row, column, names }: Props = $props();
</script>

{#if column === 'quality'}
  {#if row.upgrade}<QualityStep size="sm" current={{ quality: names(row.upgrade.currentQuality), score: row.upgrade.currentScore }}
    cutoff={{ quality: names(row.upgrade.cutoffQuality), score: row.upgrade.cutoffScore }} />{:else}—{/if}
{:else if column === 'searched'}
  {#if row.search?.lastSearched}<Timestamp value={row.search.lastSearched} />{:else}Never{/if}
{:else}{lastResultText(row.search)}{/if}
