<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import Link from '../../../ui/src/lib/components/atoms/Link/Link.svelte';
  import CodeViewer from '../../../ui/src/lib/components/molecules/CodeViewer/CodeViewer.svelte';
  import Command from '../components/Command.svelte';
  import { composeConfig, source } from '../lib/samples';

  const commands = `lootarr config defaults          # every setting, its default and what it does
lootarr config defaults --format=yaml > lootarr.yml   # the same as a commented config file
lootarr config validate --plan   # check a config and print what it would change
lootarr config schema            # every key, its type and default as JSON Schema
lootarr config export --format=yaml   # this start's settings in the other form (yaml or env)
lootarr healthcheck              # exit status for container health checks (alive while starting)
lootarr healthcheck ready        # exit status once lootarr is ready to serve`;

  const common: [string, string, string][] = [
    ['server.address', ':8090', 'Address and port of the web UI and API.'],
    ['server.basePath', '—', 'Path prefix behind a reverse proxy, for example /lootarr.'],
    ['data.dir', '/data', 'Database, secret key, backups and logs.'],
    ['log.level', 'info', 'debug, info, warn or error.'],
    ['auth.mode', 'password', 'password, local or proxy.'],
    ['plugins.dir', '—', 'Plugin modules; defaults to plugins inside data.dir.'],
  ];
</script>

<h2 id="sources">One source per start</h2>
<p>lootarr reads its settings from exactly one source each time it starts, picked in this order:</p>
<ol>
  <li><strong>A YAML file</strong>: the one named by <code>--configFile=…</code> or <code>LOOTARR_CONFIGFILE</code>, otherwise the
    first <code>lootarr.yml</code> found in <code>/etc/lootarr/</code>, <code>$XDG_CONFIG_HOME/lootarr/</code>,
    <code>~/.config/lootarr/</code> or the working folder. The file is watched: settings marked live apply without a restart.</li>
  <li><strong>Command-line arguments</strong>, such as <code>--server.address=:8090</code>.</li>
  <li><strong>Environment variables</strong> starting with <code>LOOTARR_</code>, such as <code>LOOTARR_SERVER_ADDRESS=:8090</code>.</li>
  <li><strong>The built-in defaults.</strong></li>
</ol>
<p>Sources are never mixed: when a file is used, arguments and variables are ignored, and lootarr warns about them. The three
  forms map one to one, so the key <code>server.address</code> is <code>server: {'{'} address: … {'}'}</code> in the file,
  <code>--server.address=…</code> as an argument and <code>LOOTARR_SERVER_ADDRESS=…</code> as a variable.</p>

<h2 id="secrets">Secrets are references</h2>
<p>Secrets are never written in plain text. Give them as <code>${'{'}env:NAME{'}'}</code>, which reads an environment variable,
  or <code>${'{'}file:/run/secrets/name{'}'}</code>, which reads a file such as a Docker or Kubernetes secret or a systemd
  credential. Their values are never printed.</p>

<h2 id="example">A working file</h2>
<p>This is the config of the Compose sample: TMDB for metadata, one Torznab indexer and qBittorrent.</p>
<CodeViewer code={composeConfig} language="yaml" filename="lootarr.yml" label="Example configuration file" maxHeight="30rem" />

<h2 id="commonly-changed">Commonly changed</h2>
<div class="table">
  <table>
    <thead><tr><th scope="col">Key</th><th scope="col">Default</th><th scope="col">What it does</th></tr></thead>
    <tbody>
      {#each common as [key, def, what] (key)}
        <tr><td><code>{key}</code></td><td><code>{def}</code></td><td>{what}</td></tr>
      {/each}
    </tbody>
  </table>
</div>

<h2 id="commands">Commands</h2>
<Command code={commands} label="Configuration commands" />

<h2 id="reference">Full reference</h2>
<p>Every setting, with its default, its argument and variable forms, whether it applies live and a short explanation, is in
  the <Link href={source('docs/configuration.md')} external>configuration reference</Link>, generated from the built-in schema.
  <Link href={source('deploy/lootarr.example.yml')} external>lootarr.example.yml</Link> is a commented file holding every
  default, ready to copy and edit.</p>

<style>
  td:first-child { white-space: nowrap; }
</style>
