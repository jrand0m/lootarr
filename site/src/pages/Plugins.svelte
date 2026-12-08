<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import Link from '../../../ui/src/lib/components/atoms/Link/Link.svelte';
  import CodeViewer from '../../../ui/src/lib/components/molecules/CodeViewer/CodeViewer.svelte';
  import { source } from '../lib/samples';

  const commands: [string, string][] = [
    ['lootarr plugin list', 'built-in plugins and installed modules with their status'],
    ['lootarr plugin test <file.wasm> [--settings=s.json]', 'verify a module and run its kind\'s conformance suite'],
    ['lootarr plugin load <file.wasm> [--sha256=hex]', 'install and activate a module'],
    ['lootarr plugin unload <id>', 'deactivate a module; its files stay'],
    ['lootarr plugin rollback <id>', 'make the previous version active again'],
  ];
  const config = `downloadClients:
  box:
    type: exampledl
    url: http://10.0.0.10:8080
    apiKey: \${env:BOX_API_KEY}`;
</script>

<p>Indexers, download clients, metadata sources, media servers and notifiers are all plugins with typed settings; the web UI
  draws their forms from each plugin's manifest. Most are built in. A <strong>plugin module</strong> is one more that you add
  while lootarr runs: a single WebAssembly file that works on every operating system and architecture lootarr ships for.
  Today modules can add <strong>download clients</strong>.</p>

<h2 id="sandbox">Sandboxed by design</h2>
<p>A module has no filesystem, no sockets, no environment and no clock of its own. Everything it does goes through a small set
  of host functions: logging, HTTP through lootarr's shared client (only to the hosts it declared), its own settings and the
  secrets it declared. Installing shows those hosts and secrets and asks you to confirm.</p>

<h2 id="official">Official modules</h2>
<div class="table">
  <table>
    <thead><tr><th scope="col">Module</th><th scope="col">Client</th></tr></thead>
    <tbody>
      <tr><td><code>transmission</code></td><td>Transmission 3.x and 4.x</td></tr>
      <tr><td><code>rtorrent</code></td><td>rTorrent 0.9.8 and 0.10 (XML-RPC)</td></tr>
    </tbody>
  </table>
</div>
<p>Both are built, attested and published with every release as <code>&lt;id&gt;-&lt;version&gt;.wasm</code>.</p>

<h2 id="install">Installing a module</h2>
<ul>
  <li><strong>Catalogue</strong>: Settings › Plugins &amp; integrations › Catalogue lists the modules your release offers.
    lootarr downloads, verifies and loads one without a restart; update, roll back and uninstall work the same way.</li>
  <li><strong>Drop-in</strong>: copy the <code>.wasm</code> file into the plugins folder (<code>&lt;data.dir&gt;/plugins</code>
    unless <code>plugins.dir</code> says otherwise). A running server picks it up within ten seconds.</li>
  <li><strong>Command line</strong>: <code>lootarr plugin load mymodule.wasm</code> verifies and installs it, printing the hosts
    it may contact and the secrets it may read.</li>
  <li><strong>Config</strong>: <code>plugins.install</code> lists modules (<code>id</code>, optional <code>version</code>) to
    install from the catalogue at start.</li>
</ul>
<p>Every install checks the manifest, the imports and exports and the module's capabilities, and records its SHA-256, which is
  checked again on every load.</p>

<div class="table">
  <table>
    <thead><tr><th scope="col">Command</th><th scope="col">What it does</th></tr></thead>
    <tbody>{#each commands as [cmd, what] (cmd)}<tr><td><code>{cmd}</code></td><td>{what}</td></tr>{/each}</tbody>
  </table>
</div>

<h2 id="configure">Configuring a module</h2>
<p>Once installed, a module is configured like any plugin: in the web UI, or in the config file under its kind's section with
  <code>type: &lt;module id&gt;</code>.</p>
<CodeViewer code={config} language="yaml" filename="lootarr.yml" label="A module in the config file" download={false} />

<h2 id="write">Write your own</h2>
<p>Modules are written in Go with the SDK in the repository. The <Link href={source('docs/plugins.md')} external>plugin guide</Link>
  covers the limits, network access, the catalogue and how to lock it down, testing, building and publishing, the ABI, the
  manifest and the settings schema.</p>
