<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import Banner from '../../../ui/src/lib/components/molecules/Banner/Banner.svelte';
  import Link from '../../../ui/src/lib/components/atoms/Link/Link.svelte';
  import Command from '../components/Command.svelte';
  import { href } from '../lib/paths';
  import { source } from '../lib/samples';

  const plan = `lootarr migrate plan --from=sonarr --url=http://sonarr:8989 --api-key-env=SONARR_API_KEY`;
  const run = `lootarr migrate run --from=sonarr --url=http://sonarr:8989 --api-key-env=SONARR_API_KEY \\
  --path-rewrite=/data/media:/media --history-days=90 --write-config=migrated.yml`;
  const reset = `printf '%s\\n' "$NEW_PASSWORD" | lootarr admin reset-password      # add --username=… to rename
printf '%s\\n' "$NEW_PASSWORD" | docker exec -i lootarr /lootarr admin reset-password`;
</script>

<h2 id="password">1. Choose the admin password</h2>
<p>Open lootarr in the browser (port <code>8090</code> unless you changed it). The first screen asks for the admin
  password; the user name is <code>admin</code>, and everyone in the household signs in with it.</p>
<p>Once it is set, lootarr shows the <strong>API key</strong> for scripts, request tools and dashboards. You can copy it again
  later under Settings › General. The screen also says where the configuration comes from: a file, arguments, variables
  or the defaults.</p>
<p>Sign-in has three modes, set with <code>auth.mode</code>: <code>password</code> (the default), <code>local</code>, which
  lets devices on private networks in without one, and <code>proxy</code>, which trusts the user name your reverse proxy
  sends.</p>

<h3 id="reset">Forgot the password?</h3>
<p>Pipe a new one in. The running server keeps going and every session is signed out.</p>
<Command code={reset} label="Reset the admin password" />

<h2 id="migrate">2. Bring an existing setup across (optional)</h2>
<p>lootarr can read an existing Sonarr, Radarr, Lidarr or Prowlarr installation and add its library, download queue,
  history, profiles, custom formats, naming and indexers, so you do not add everything again.</p>

<h3 id="migrate-ui">In the web UI</h3>
<ol>
  <li>Open <strong>System › Migration</strong>.</li>
  <li>Choose the apps to read from, with each one's address and API key. Keys are used for this run only and never stored;
    each field has a Test button.</li>
  <li>Pick the categories to bring across and how many days of history to keep (up to 365).</li>
  <li>If the old apps saw your media under another path, give a source prefix and lootarr's prefix, for example
    <code>/data/media</code> → <code>/media</code>.</li>
  <li>Review the plan: every object with its outcome and reason. Leave out what you do not want, then apply it.</li>
</ol>
<p>Parts the config file already manages are flagged before the run, and the plan offers a config snippet for anything
  that belongs in your file, with the API-key variables listed one per line.</p>

<h3 id="migrate-cli">From the command line</h3>
<p>The same migration runs offline against the data directory of the configuration you give it. Stop lootarr first.
  Source API keys come from a file or a variable, never from the command line.</p>
<Command code={plan} label="Plan a migration" />
<Command code={run} label="Run a migration" />
<p>Flags: <code>--from=sonarr|radarr|lidarr|prowlarr</code>, <code>--url</code>, <code>--api-key-file</code> or
  <code>--api-key-env</code>, <code>--scope=library,downloads,…</code>, <code>--path-rewrite=/from:/to</code>,
  <code>--history-days=N</code>, <code>--activate</code>, <code>--exclude=id,…</code>, <code>--json</code> and
  <code>--write-config=PATH</code>.</p>

<Banner tone="info" icon="shadow" title="Try it next to your current setup">
  Imported kinds start inactive unless you pass <code>--activate</code> (or tick “Start imported kinds active”). In
  <strong>shadow mode</strong> lootarr decides everything and records what it would grab, without touching your download
  client or files, so you can compare it with the apps you run today before switching over.
</Banner>

<h2 id="next">Next</h2>
<ul>
  <li><a href={href('/docs/configuration/')}>Keep the configuration in a file</a>, for example in Git.</li>
  <li><a href={href('/docs/plugins/')}>Add a download client as a plugin module</a> if yours is not built in.</li>
  <li>Using Jellyseerr or Homepage? lootarr can answer the parts of the Sonarr, Radarr, Lidarr and Prowlarr APIs they use;
    see <Link href="{source('README.md')}#using-lootarr-with-jellyseerr-or-homepage" external>the README</Link>.</li>
</ul>
