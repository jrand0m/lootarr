<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import Link from '../../../ui/src/lib/components/atoms/Link/Link.svelte';
  import Banner from '../../../ui/src/lib/components/molecules/Banner/Banner.svelte';
  import SetupPicker from '../components/SetupPicker.svelte';
  import { morePlatforms } from '../lib/setup';
  import { source, tag } from '../lib/samples';
  import { href } from '../lib/paths';
</script>

<p>Every path below is the matching sample from the repository's <code>deploy/</code> folder, pinned to
  <strong class="num">{tag}</strong>. Each runs lootarr unprivileged, with a health check and a restart policy, and keeps
  secrets as references only.</p>

<Banner tone="info" icon="info" title="One filesystem for downloads and the library">
  Mount them at the same path in lootarr and in your download client, so imports are instant hardlinks instead of copies.
</Banner>

<h2 id="setup">Pick your platform</h2>
<SetupPicker />

<h2 id="defaults">Defaults</h2>
<div class="table">
  <table>
    <thead><tr><th scope="col"></th><th scope="col">Container</th><th scope="col">Native</th></tr></thead>
    <tbody>
      <tr><th scope="row">Port</th><td>8090</td><td>8090</td></tr>
      <tr><th scope="row">Data</th><td><code>/data</code></td><td><code>/var/lib/lootarr</code></td></tr>
      <tr><th scope="row">Config</th><td><code>/etc/lootarr/lootarr.yml</code></td><td><code>/etc/lootarr/lootarr.yml</code></td></tr>
      <tr><th scope="row">User</th><td>65532:65532</td><td><code>lootarr</code></td></tr>
      <tr><th scope="row">Media</th><td><code>/media</code>, read-write (read-only for shadow mode)</td><td>your path</td></tr>
    </tbody>
  </table>
</div>
<p>Without a config file lootarr runs on its defaults (or <code>LOOTARR_*</code> variables) and you configure it in the web
  UI. <a href={href('/docs/configuration/')}>How configuration works</a></p>

<h2 id="more">More platforms</h2>
<p>These have a tested sample with its own instructions, but no quick path here:</p>
<ul class="more">
  {#each morePlatforms as m (m.sample)}<li><Link href={source(m.sample)} external>{m.label}</Link></li>{/each}
</ul>
<p>The <Link href={source('deploy/README.md')} external>deployment overview</Link> lists them all, with backup and upgrade
  steps for each.</p>

<style>
  tbody th { font-weight: var(--weight-medium); white-space: nowrap; }
  .more { columns: 2 14rem; display: block; }
  .more li { margin-bottom: var(--space-2); break-inside: avoid; }
</style>
