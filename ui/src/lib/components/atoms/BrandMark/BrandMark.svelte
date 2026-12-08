<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  BrandMark: the app's mark, two ships lashed deck to deck with gold crossing the rails, drawn on
  a 16 x 16 pixel grid. Decorative by default (the wordmark or a label names the app); pass
  `label` when the mark stands alone. `size` is a CSS length; whole multiples of 16 px stay sharp.
-->
<script lang="ts">
  import { markRuns, markSea } from './marks';

  let { size = '1.5rem', label }: { size?: string; label?: string } = $props();
</script>

<svg
  class="brand-mark"
  viewBox="0 0 16 16"
  shape-rendering="crispEdges"
  style:width={size}
  style:height={size}
  role={label ? 'img' : undefined}
  aria-label={label}
  aria-hidden={label ? undefined : 'true'}
>
  <rect width="16" height="16" rx="2.5" fill={markSea} />
  {#each markRuns as run (run.fill)}<path fill={run.fill} d={run.d} />{/each}
</svg>

<style>
  .brand-mark { display: block; flex: none; }
</style>
