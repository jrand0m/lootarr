<script lang="ts">
  import Button from '../../../ui/src/lib/components/atoms/Button/Button.svelte';
  import Icon from '../../../ui/src/lib/components/atoms/Icon/Icon.svelte';
  import type { IconName } from '../../../ui/src/lib/components/atoms/Icon/icons';
  import BayGrid, { type BayCell, type BayState } from '../../../ui/src/lib/components/atoms/BayGrid/BayGrid.svelte';
  import SetupPicker from '../components/SetupPicker.svelte';
  import { href } from '../lib/paths';
  import { repo, tag } from '../lib/samples';

  const pipeline: [string, string][] = [
    ['Watch', 'Monitored movies, series, artists and albums, from TMDB and MusicBrainz.'],
    ['Search', 'Torznab and Newznab indexers, built-in tracker definitions and RSS, managed in the same app.'],
    ['Decide', 'Quality profiles, custom formats and cutoffs pick the best release, and say why.'],
    ['Download', 'qBittorrent or SABnzbd-compatible clients, with a live queue and stall detection.'],
    ['Import', 'Hardlink first, renamed by your templates; upgrades keep the old file in a recycle folder.'],
    ['Announce', 'Plex refresh, then ntfy, Pushover, webhooks and other notification services.'],
  ];

  const features: { icon: IconName; title: string; body: string; link?: [string, string] }[] = [
    { icon: 'diff', title: 'Every decision explained', body: 'Interactive search shows why each release was accepted or rejected. Automatic grabs, removals and retries carry the rule and the evidence behind them.' },
    { icon: 'shadow', title: 'Shadow mode', body: 'Per media kind, lootarr decides everything and records what it would grab, without touching your download client or files. Run it beside your current setup and compare.' },
    { icon: 'swap', title: 'Migration built in', body: 'Bring an existing Sonarr, Radarr, Lidarr or Prowlarr across: library, queue, history, profiles, custom formats and naming, with a plan you review first.', link: ['/docs/first-run/', 'How migration works'] },
    { icon: 'shield', title: 'Nothing unsafe reaches the library', body: 'Releases whose payload holds executables are removed, blocklisted and searched again automatically, before anything is imported.' },
    { icon: 'plug', title: 'Fits the tools you have', body: 'Request managers and dashboards such as Jellyseerr and Homepage talk to lootarr through compatible APIs. AI assistants can ask what is downloading over MCP.' },
    { icon: 'file', title: 'Configuration as code', body: 'One YAML file, watched and applied live, with secrets as references. Anything set in the UI can be exported to the file.', link: ['/docs/configuration/', 'Configuration'] },
  ];

  // An illustration of the web UI's bay plan: one cell per episode, each state with its own
  // fill pattern so the grid reads without colour.
  const season: BayState[] = ['have', 'have', 'have', 'have', 'have', 'upgrade', 'have', 'have', 'downloading', 'queued', 'missing', 'unaired'];
  const cells: BayCell[] = season.map((state, i) => ({ state, label: `Episode ${i + 1}` }));
</script>

<section class="hero">
  <div class="wrap hero-grid">
    <div class="pitch">
      <p class="eyebrow">Self-hosted media automation</p>
      <h1>Your whole media stack in one process that idles at 20&nbsp;MiB.</h1>
      <p class="sub">lootarr watches for the movies, series and music you want, searches your indexers, sends the best release
        to your download client and files it into your library. Indexer management included: one static binary, one SQLite
        file.</p>
      <div class="cta">
        <Button variant="primary" size="lg" href="#setup" iconEnd="arrow-down">Install lootarr</Button>
        <Button size="lg" href={repo}>Source on GitHub</Button>
      </div>
      <p class="meta">Free software, AGPL-3.0 · Linux, macOS and Windows on x86_64 and arm64 · <span class="num">{tag}</span></p>
    </div>
    <figure class="weight" aria-labelledby="weight-cap">
      <figcaption id="weight-cap">Memory use</figcaption>
      <div class="row">
        <span class="label">The usual separate apps</span>
        <span class="bar"><span class="fill old" style:width="100%"></span></span>
        <span class="value num">about 1 GB</span>
      </div>
      <div class="row">
        <span class="label">lootarr, idle</span>
        <span class="bar"><span class="fill new" style:width="2%"></span></span>
        <span class="value num">~20 MiB</span>
      </div>
      <p class="note">Indexer manager, TV, movies and music in one process. Busy, with a download running and the web UI open:
        about 45 MiB.</p>
    </figure>
  </div>
</section>

<section class="setup" id="setup" aria-labelledby="setup-title">
  <div class="wrap">
    <header class="section-head">
      <p class="eyebrow">Quick setup</p>
      <h2 id="setup-title">Running in one paste</h2>
      <p>Pick your platform. Every path is the tested sample from the repository, pinned to <span class="num">{tag}</span>,
        unprivileged and health-checked.</p>
    </header>
    <div class="setup-card"><SetupPicker details={false} /></div>
    <p class="more">Kubernetes, Swarm, Nomad, NixOS, Proxmox and more: <a href="{href('/docs/install/')}#more">all install options</a>.</p>
  </div>
</section>

<section class="pipeline" aria-labelledby="pipeline-title">
  <div class="wrap">
    <header class="section-head">
      <p class="eyebrow">One pipeline</p>
      <h2 id="pipeline-title">One process and one queue for every media kind</h2>
      <p>Search, decision, download, import and cleanup share one pipeline, so a season pack is one grab, a stalled torrent is
        noticed by the component that grabbed it, and every rejection carries its reason.</p>
    </header>
    <ol class="stages">
      {#each pipeline as [name, body], i (name)}
        <li><span class="n num">{String(i + 1).padStart(2, '0')}</span><h3>{name}</h3><p>{body}</p></li>
      {/each}
    </ol>
    <figure class="bay">
      <BayGrid {cells} label="Season 2" legend />
      <figcaption>The bay plan in the web UI: every episode, track or file of an item in one grid, each state with its own
        pattern so it reads without colour.</figcaption>
    </figure>
  </div>
</section>

<section class="features" aria-labelledby="features-title">
  <div class="wrap">
    <header class="section-head">
      <p class="eyebrow">Built to be trusted</p>
      <h2 id="features-title">Quiet when healthy, clear when stuck</h2>
    </header>
    <ul class="cards">
      {#each features as f (f.title)}
        <li class="card">
          <span class="icon"><Icon name={f.icon} /></span>
          <h3>{f.title}</h3>
          <p>{f.body}</p>
          {#if f.link}<a href={href(f.link[0])}>{f.link[1]}</a>{/if}
        </li>
      {/each}
    </ul>
  </div>
</section>

<section class="numbers" aria-labelledby="numbers-title">
  <div class="wrap numbers-grid">
    <header class="section-head">
      <p class="eyebrow">Light enough for a Pi</p>
      <h2 id="numbers-title">Leaves your board free for everything else</h2>
      <p>Compiled to native code for the machine it runs on. A Raspberry Pi, a NAS or a small VPS runs it next to the download
        client and the media server.</p>
    </header>
    <dl class="figures">
      <div><dt>Idle memory</dt><dd class="num">16–25 MiB</dd></div>
      <div><dt>Busy</dt><dd class="num">~45 MiB</dd></div>
      <div><dt>Binary, web UI included</dt><dd class="num">~18 MiB</dd></div>
      <div><dt>Container image</dt><dd class="num">~20 MB</dd></div>
      <div><dt>Runtime dependencies</dt><dd>None</dd></div>
      <div><dt>Storage</dt><dd>One SQLite file</dd></div>
    </dl>
  </div>
</section>

<section class="verify" aria-labelledby="verify-title">
  <div class="wrap verify-grid">
    <div>
      <p class="eyebrow">Verifiable</p>
      <h2 id="verify-title">Check every byte you run</h2>
      <p>Builds are reproducible: anyone can rebuild a tag and get the same bytes. Each release ships checksums, an SBOM per
        archive and image, build-provenance attestations and a keyless cosign signature on the image.</p>
      <a href={href('/docs/verify/')}>How to verify a release</a>
    </div>
    <div class="status">
      <p class="eyebrow">Status</p>
      <p>Movies, TV and music work today; books are planned. lootarr is young: expect changes to the configuration and database
        until 1.0, and read the <a href="{repo}/blob/master/CHANGELOG.md">changelog</a> before upgrading.</p>
    </div>
  </div>
</section>

<section class="closing">
  <div class="wrap closing-inner">
    <h2>Try it beside what you run today</h2>
    <p>Start in shadow mode with your media mounted read-only, watch what it would grab, then switch over when you trust it.</p>
    <div class="cta">
      <Button variant="primary" size="lg" href={href('/docs/install/')}>Install lootarr</Button>
      <Button size="lg" href={href('/docs/first-run/')}>First run and migration</Button>
    </div>
  </div>
</section>

<style>
  section { padding-block: var(--space-16); }
  .section-head { display: grid; gap: var(--space-3); max-width: 46rem; margin-bottom: var(--space-8); }
  .section-head h2 { font-size: var(--text-headline); letter-spacing: -0.015em; }
  .section-head p:not(.eyebrow) { color: var(--ink-muted); font-size: var(--text-lg); }

  /* Hero */
  .hero { padding-block: var(--space-12) var(--space-16); background: var(--surface-raised); border-bottom: var(--border-w) solid var(--line); }
  .hero-grid { display: grid; gap: var(--space-10); align-items: center; }
  @media (width >= 64rem) { .hero-grid { grid-template-columns: 1.25fr 1fr; gap: var(--space-16); } }
  .pitch { display: grid; gap: var(--space-5); }
  h1 { font-size: var(--text-display); line-height: 1.05; letter-spacing: -0.03em; max-width: 16ch; }
  .sub { font-size: var(--text-lg); color: var(--ink-muted); max-width: 54ch; }
  .cta { display: flex; flex-wrap: wrap; gap: var(--space-3); }
  .meta { font-size: var(--text-md); color: var(--ink-subtle); }

  .weight { display: grid; gap: var(--space-4); margin: 0; padding: var(--space-6); background: var(--surface-ground); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); }
  .weight figcaption { font-size: var(--text-sm); font-weight: var(--weight-semibold); color: var(--ink-muted); }
  .row { display: grid; grid-template-columns: 1fr auto; gap: var(--space-1) var(--space-3); align-items: center; }
  .row .label { font-size: var(--text-md); font-weight: var(--weight-medium); }
  .row .value { font-size: var(--text-md); color: var(--ink-muted); }
  .bar { grid-column: 1 / -1; grid-row: 2; height: 0.75rem; background: var(--surface-sunken); border-radius: var(--radius-xs); overflow: hidden; }
  .fill { display: block; height: 100%; min-width: 4px; border-radius: var(--radius-xs); }
  .fill.old { background: var(--tone-neutral-solid); }
  .fill.new { background: var(--accent); }
  .weight .note { font-size: var(--text-md); color: var(--ink-muted); }

  /* Quick setup */
  .setup { background: var(--surface-ground); }
  .setup-card { padding: var(--space-6); background: var(--surface-raised); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); }
  @media (width < 48rem) { .setup-card { padding: var(--space-4); margin-inline: calc(var(--space-2) * -1); } }
  .more { margin-top: var(--space-4); color: var(--ink-muted); }

  /* Pipeline */
  .pipeline { background: var(--surface-raised); border-block: var(--border-w) solid var(--line); }
  .stages { display: grid; gap: var(--space-px); padding: 0; list-style: none; grid-template-columns: repeat(auto-fit, minmax(14rem, 1fr)); background: var(--line); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); overflow: hidden; }
  .stages li { display: grid; gap: var(--space-2); align-content: start; padding: var(--space-5); background: var(--surface-raised); }
  .stages .n { font-size: var(--text-sm); font-weight: var(--weight-semibold); color: var(--accent-ink); }
  .stages h3 { font-size: var(--text-lg); }
  .stages p { font-size: var(--text-md); color: var(--ink-muted); }
  .bay { display: grid; gap: var(--space-3); margin: var(--space-8) 0 0; max-width: 40rem; }
  .bay figcaption { font-size: var(--text-md); color: var(--ink-muted); }

  /* Features */
  .cards { display: grid; gap: var(--space-4); padding: 0; list-style: none; grid-template-columns: repeat(auto-fit, minmax(18rem, 1fr)); }
  .card { display: grid; gap: var(--space-2); align-content: start; padding: var(--space-6); background: var(--surface-raised); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); }
  .card .icon { display: grid; place-items: center; width: 2.25rem; height: 2.25rem; margin-bottom: var(--space-2); color: var(--accent-ink); background: var(--accent-tint); border-radius: var(--radius-md); }
  .card h3 { font-size: var(--text-lg); }
  .card p { color: var(--ink-muted); }
  .card a { margin-top: var(--space-1); font-weight: var(--weight-medium); }

  /* Numbers */
  .numbers { background: var(--surface-raised); border-block: var(--border-w) solid var(--line); }
  .numbers-grid { display: grid; gap: var(--space-8); }
  @media (width >= 64rem) { .numbers-grid { grid-template-columns: 1fr 1.2fr; align-items: start; } .numbers-grid .section-head { margin-bottom: 0; } }
  .figures { display: grid; grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr)); gap: var(--space-px); margin: 0; background: var(--line); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); overflow: hidden; }
  .figures div { display: grid; gap: var(--space-1); padding: var(--space-5); background: var(--surface-raised); }
  .figures dt { font-size: var(--text-sm); color: var(--ink-muted); }
  .figures dd { margin: 0; font-size: var(--text-xl); font-weight: var(--weight-semibold); }

  /* Verify + status */
  .verify-grid { display: grid; gap: var(--space-8); }
  @media (width >= 64rem) { .verify-grid { grid-template-columns: 1.4fr 1fr; } }
  .verify-grid > div { display: grid; gap: var(--space-3); align-content: start; }
  .verify h2 { font-size: var(--text-headline); letter-spacing: -0.015em; }
  .verify p:not(.eyebrow) { color: var(--ink-muted); }
  .status { padding: var(--space-6); border: var(--border-w) solid var(--tone-warn-line); background: var(--tone-warn-tint); border-radius: var(--radius-lg); }
  .status p:not(.eyebrow) { color: var(--ink); }

  /* Closing */
  .closing { padding-bottom: 0; }
  .closing-inner { display: grid; gap: var(--space-4); justify-items: start; padding-block: var(--space-12); border-top: var(--border-w) solid var(--line); }
  .closing h2 { font-size: var(--text-headline); letter-spacing: -0.015em; }
  .closing p { color: var(--ink-muted); font-size: var(--text-lg); }
</style>
