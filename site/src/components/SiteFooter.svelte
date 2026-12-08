<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import { href } from '../lib/paths';
  import { docs } from '../routes';
  import { repo, source, tag } from '../lib/samples';
</script>

<footer class="site-footer">
  <div class="wrap grid">
    <div class="about">
      <p class="name">lootarr <span class="num">{tag}</span></p>
      <p>Copyright © 2026 jrand0m. All rights reserved. Source available under the <a href={source('LICENSE')}>PolyForm Strict License 1.0.0</a>.</p>
      <p class="fine">An independent, clean-room implementation. Not affiliated with or endorsed by Sonarr, Radarr, Lidarr, Readarr, Prowlarr or their authors, and contains no code from those projects.</p>
    </div>
    <nav aria-label="Documentation">
      <p class="head">Docs</p>
      <ul>{#each docs as d (d.path)}<li><a href={href(d.path)}>{d.nav}</a></li>{/each}</ul>
    </nav>
    <nav aria-label="Project">
      <p class="head">Project</p>
      <ul>
        <li><a href={repo}>Source code</a></li>
        <li><a href="{repo}/releases">Releases</a></li>
        <li><a href={source('CHANGELOG.md')}>Changelog</a></li>
        <li><a href={source('SECURITY.md')}>Security</a></li>
        <li><a href="{repo}/issues">Issues</a></li>
      </ul>
    </nav>
  </div>
</footer>

<style>
  .site-footer { padding: var(--space-10) 0 var(--space-12); background: var(--surface-sunken); border-top: var(--border-w) solid var(--line); font-size: var(--text-md); }
  .grid { display: grid; gap: var(--space-8); grid-template-columns: 1fr; }
  @media (width >= 48rem) { .grid { grid-template-columns: 2fr 1fr 1fr; } }
  .about { display: grid; gap: var(--space-2); align-content: start; }
  .name { font-weight: var(--weight-semibold); }
  .name .num { margin-left: var(--space-1); font-weight: var(--weight-regular); color: var(--ink-subtle); }
  .fine { font-size: var(--text-sm); color: var(--ink-muted); max-width: 52ch; }
  .head { margin-bottom: var(--space-2); font-size: var(--text-sm); font-weight: var(--weight-semibold); color: var(--ink-muted); }
  ul { display: grid; gap: var(--space-1); padding: 0; list-style: none; }
  ul a { display: inline-block; padding: var(--space-1) 0; color: var(--ink); text-decoration: none; }
  ul a:hover { color: var(--accent-ink); text-decoration: underline; }
</style>
