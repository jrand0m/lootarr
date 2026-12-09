<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import Button from '../../../ui/src/lib/components/atoms/Button/Button.svelte';
  import StatusBadge from '../../../ui/src/lib/components/atoms/StatusBadge/StatusBadge.svelte';
  import BayGrid, { type BayCell, type BayState } from '../../../ui/src/lib/components/atoms/BayGrid/BayGrid.svelte';
  import SetupPicker from '../components/SetupPicker.svelte';
  import { href } from '../lib/paths';
  import { repo, source, tag } from '../lib/samples';

  const pipeline: [string, string][] = [
    ['Watch', 'The movies, series, artists and albums you monitor, with TMDB and MusicBrainz metadata.'],
    ['Search', 'Torznab and Newznab indexers, built-in tracker definitions and RSS, managed in the same app.'],
    ['Decide', 'Quality profiles, custom formats and cutoffs pick the best release, and say why.'],
    ['Download', 'qBittorrent or a SABnzbd-compatible client, with a live queue and stall detection.'],
    ['Import', 'Hardlink first, renamed by your templates; an upgrade keeps the old file in a recycle folder.'],
    ['Announce', 'A Plex refresh, then ntfy, Pushover, webhooks or other notification services.'],
  ];

  // Example data: one episode, four releases, each with the decision and the reason the web UI shows.
  const releases: { title: string; size: string; value: string; reason?: string; why: string }[] = [
    { title: 'Example.Show.S02E07.1080p.WEB-DL.H264', size: '2.1 GB', value: 'grab', why: 'Meets the cutoff of the HD profile with the highest format score.' },
    { title: 'Example.Show.S02E07.720p.HDTV.x264', size: '0.9 GB', value: 'outranked', why: 'Passes the profile; ranks below the 1080p WEB-DL.' },
    { title: 'Example.Show.S02E07.2160p.WEB-DL.HDR', size: '9.8 GB', value: 'declined', reason: 'preference', why: '2160p exceeds the Living-room TV profile.' },
    { title: 'Example.Show.S02E07.1080p.WEB.x265', size: '1.4 GB', value: 'declined', reason: 'safety', why: 'The payload contains an executable, so it is removed and blocklisted.' },
  ];

  // An illustration of the web UI's bay plan: one cell per episode, each state with its own
  // fill pattern so the grid reads without colour.
  const season: BayState[] = ['have', 'have', 'have', 'have', 'have', 'upgrade', 'have', 'have', 'downloading', 'queued', 'missing', 'unaired'];
  const cells: BayCell[] = season.map((state, i) => ({ state, label: `Episode ${i + 1}` }));

  const tools: [string, string][] = [
    ['Jellyseerr and Homepage', 'Talk to lootarr through the parts of the Sonarr, Radarr, Lidarr and Prowlarr APIs they use. Off until you switch each one on.'],
    ['qBittorrent, SABnzbd', 'Built in. Transmission and rTorrent arrive as sandboxed plugin modules.'],
    ['Plex', 'Refreshed after every import.'],
    ['ntfy, Pushover, webhooks', 'Built in; Telegram, Discord, e-mail and more through notification service URLs.'],
    ['AI assistants', 'Ask what is downloading or whether anything is unhealthy over the Model Context Protocol; requests only with a write-scoped key.'],
  ];

  const spec: [string, string][] = [
    ['Idle memory', '36 MiB RSS empty, 44 MiB with 5 000 movies'],
    ['Busy, real library and ~700 torrents in the client', '~110 MiB RSS'],
    ['Binary', 'one static file, 28–31 MiB, web UI embedded'],
    ['Container image', '~12 MB compressed, linux/amd64 and linux/arm64'],
    ['Runtime dependencies', 'none: no runtime, interpreter or database server'],
    ['Storage', 'one SQLite file plus one key file'],
    ['Platforms', 'Linux, macOS, Windows on x86_64 and arm64'],
    ['Web UI', 'under 100 KiB gzipped on first load, live updates without polling'],
  ];

  let bay = $state<HTMLElement>();
  let checked = $state(false);
  $effect(() => {
    if (!bay || typeof IntersectionObserver === 'undefined') return;
    const io = new IntersectionObserver(([e]) => { if (e.isIntersecting) { checked = true; io.disconnect(); } }, { threshold: 0.6 });
    io.observe(bay);
    return () => io.disconnect();
  });
</script>

<div class="wrap home">
  <header class="hero">
    <h1>Your whole media stack in one process that idles under 50&nbsp;MiB.</h1>
    <p class="sub">lootarr watches for the movies, series and music you want, searches your indexers, sends the best release to
      your download client and files it into your library. The indexer manager is built in: one static binary, one SQLite
      file.</p>
    <div class="cta">
      <Button variant="primary" size="lg" href="#setup" class="to-setup">Install lootarr</Button>
      <Button size="lg" href={repo}>Source on GitHub</Button>
    </div>
    <p class="meta">Source available · Linux, macOS, Windows · x86_64 and arm64</p>
  </header>

  <aside class="rail" id="setup" aria-labelledby="setup-title">
    <div class="rail-card">
      <div class="rail-cap">
        <h2 id="setup-title">Install in one paste</h2>
        <span class="num">{tag}</span>
      </div>
      <div class="rail-body">
        <SetupPicker details={false} />
        <p class="rail-more">Every path is the tested sample from the repository: unprivileged, health-checked, pinned. Helm,
          Kubernetes, Swarm, Nomad, NixOS, Proxmox and more: <a href="{href('/docs/install/')}#more">all install options</a>.</p>
      </div>
    </div>
  </aside>

  <div class="story">
    <section aria-labelledby="weight-title">
      <h2 id="weight-title">About a gigabyte, down to 44 MiB</h2>
      <p>Running the usual set of separate apps on managed runtimes costs about a gigabyte of RAM. lootarr does the same job in
        one native process, which leaves a Raspberry Pi, a NAS or a small VPS free for the download client and the media
        server.</p>
      <figure class="weight">
        <div class="row">
          <span class="label">The usual separate apps</span><span class="value num">about 1 GB</span>
          <span class="bar"><span class="fill old"></span></span>
        </div>
        <div class="row">
          <span class="label">lootarr at idle, 5 000 movies</span><span class="value num">44 MiB</span>
          <span class="bar"><span class="fill new"></span></span>
        </div>
        <figcaption>Bars to scale. On a real server with a full library and about 700 torrents in its download client, lootarr uses about 110 MiB.</figcaption>
      </figure>
    </section>

    <section aria-labelledby="pipeline-title">
      <h2 id="pipeline-title">One pipeline for every media kind</h2>
      <p>TV, movies and music share one process and one queue. A season pack is one grab, a stalled torrent is noticed by the
        component that grabbed it, and every rejection carries its reason.</p>
      <ol class="flow">
        {#each pipeline as [name, body] (name)}<li><h3>{name}</h3><p>{body}</p></li>{/each}
      </ol>
    </section>

    <section aria-labelledby="decide-title">
      <h2 id="decide-title">Every decision comes with its reason</h2>
      <p>Interactive search shows why each release was accepted or rejected. Automatic grabs, removals and retries carry the same
        rule and evidence, so nothing happens without an explanation you can read.</p>
      <figure class="decisions">
        <figcaption><span>One episode, four releases</span><span class="tag">Example data</span></figcaption>
        <ul>
          {#each releases as r (r.title)}
            <li>
              <span class="title">{r.title}</span>
              <span class="size num">{r.size}</span>
              <span class="badges">
                <StatusBadge family="automation" value={r.value} size="sm" />
                {#if r.reason}<StatusBadge family="reason" value={r.reason} size="sm" />{/if}
              </span>
              <span class="why">{r.why}</span>
            </li>
          {/each}
        </ul>
      </figure>
    </section>

    <section aria-labelledby="bay-title">
      <h2 id="bay-title">The state of everything, at a glance</h2>
      <p>The bay plan shows every episode of a season, every track of an album or every file of a download in one grid. Each state
        has its own pattern as well as its colour, so it reads without colour too.</p>
      <figure class="bay" class:checked bind:this={bay}>
        <BayGrid {cells} label="Season 2" legend />
        <figcaption>Season 2, as the web UI draws it. Example data.</figcaption>
      </figure>
    </section>

    <section aria-labelledby="switch-title">
      <h2 id="switch-title">Switch over at your own pace</h2>
      <p><strong>Shadow mode</strong> lets lootarr decide everything for a media kind and record what it would grab, without
        touching your download client or files. Run it beside the apps you use today and compare.</p>
      <p><strong>Migration</strong> reads an existing Sonarr, Radarr, Lidarr or Prowlarr: library, queue, history, profiles,
        custom formats, naming and indexers. You review the plan, object by object, before anything is written.</p>
      <p><a href={href('/docs/first-run/')}>First run and migration</a></p>
    </section>

    <section aria-labelledby="tools-title">
      <h2 id="tools-title">Works with what you already run</h2>
      <dl class="tools">
        {#each tools as [name, body] (name)}<div><dt>{name}</dt><dd>{body}</dd></div>{/each}
      </dl>
    </section>

    <section aria-labelledby="spec-title">
      <h2 id="spec-title">Spec sheet</h2>
      <div class="table">
        <table>
          <tbody>{#each spec as [k, v] (k)}<tr><th scope="row">{k}</th><td>{v}</td></tr>{/each}</tbody>
        </table>
      </div>
      <p>Configuration lives in one YAML file, watched and applied live, with secrets as references.
        <a href={href('/docs/configuration/')}>How configuration works</a></p>
    </section>

    <section aria-labelledby="verify-title">
      <h2 id="verify-title">Check every byte you run</h2>
      <p>Builds are reproducible: anyone can rebuild a tag and get the same bytes. Each release ships checksums, an SBOM per
        archive and image, build-provenance attestations and a keyless cosign signature on the image.
        <a href={href('/docs/verify/')}>How to verify a release</a></p>
      <div class="status">
        <p><strong>Status:</strong> movies, TV and music work today; books are planned. lootarr is young, so expect changes to the
          configuration and database until 1.0, and read the <a href={source('CHANGELOG.md')}>changelog</a> before upgrading.</p>
      </div>
    </section>
  </div>
</div>

<section class="closing" aria-labelledby="closing-title">
  <div class="wrap closing-inner">
    <h2 id="closing-title">Try it beside what you run today</h2>
    <p>Start in shadow mode with your media mounted read-only, watch what it would grab, and switch over when you trust it.</p>
    <div class="cta">
      <Button variant="primary" size="lg" href={href('/docs/install/')}>Install lootarr</Button>
      <Button size="lg" href={href('/docs/first-run/')}>First run and migration</Button>
    </div>
  </div>
</section>

<style>
  .home {
    display: grid;
    grid-template-areas: 'hero' 'rail' 'story';
    gap: var(--space-10);
    padding-top: var(--space-12);
  }
  @media (width >= 68rem) {
    .home { grid-template-columns: minmax(0, 1fr) 33rem; grid-template-areas: 'hero rail' 'story rail'; column-gap: var(--space-12); row-gap: var(--space-4); padding-top: var(--space-16); }
  }
  .hero { grid-area: hero; display: grid; gap: var(--space-5); align-content: start; }
  .rail { grid-area: rail; min-width: 0; }
  .story { grid-area: story; display: grid; gap: var(--space-16); min-width: 0; padding-top: var(--space-8); }

  h1 { font-size: var(--text-display); line-height: 1.04; letter-spacing: -0.03em; max-width: 15ch; }
  .sub { font-size: var(--text-lg); color: var(--ink-muted); max-width: 52ch; }
  .cta { display: flex; flex-wrap: wrap; gap: var(--space-3); }
  .meta { font-size: var(--text-md); color: var(--ink-subtle); }
  @media (width >= 68rem) { .hero :global(.to-setup) { display: none; } }

  /* The install rail: sticky beside the story on wide screens, right after the pitch on phones. */
  .rail-card { background: var(--surface-raised); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); box-shadow: var(--shadow-md); overflow: hidden; }
  @media (width >= 68rem) {
    .rail-card { position: sticky; top: var(--space-4); display: flex; flex-direction: column; max-height: calc(100dvh - var(--space-8)); }
    .rail-body { overflow-y: auto; overscroll-behavior: contain; }
  }
  .rail-cap { display: flex; align-items: baseline; justify-content: space-between; gap: var(--space-3); padding: var(--space-3) var(--space-5); background: var(--shell-bg); color: var(--shell-ink); }
  .rail-cap h2 { font-size: var(--text-base); }
  .rail-cap .num { font-size: var(--text-sm); color: var(--shell-ink-muted); }
  .rail-body { display: grid; gap: var(--space-5); padding: var(--space-5); min-width: 0; }
  .rail-more { font-size: var(--text-md); color: var(--ink-muted); }
  @media (width < 48rem) { .rail-card { margin-inline: calc(var(--space-2) * -1); } .rail-body { padding: var(--space-4); } }

  /* Story sections */
  section { display: grid; gap: var(--space-4); min-width: 0; }
  .story h2 { font-size: var(--text-headline); line-height: 1.12; letter-spacing: -0.02em; max-width: 22ch; }
  .story p { color: var(--ink-muted); font-size: var(--text-lg); max-width: 60ch; }
  .story p strong { color: var(--ink); }

  .weight { display: grid; gap: var(--space-4); margin: var(--space-2) 0 0; }
  .row { display: grid; grid-template-columns: 1fr auto; gap: var(--space-1-5) var(--space-3); align-items: baseline; }
  .row .label { font-weight: var(--weight-medium); }
  .row .value { color: var(--ink-muted); }
  .bar { grid-column: 1 / -1; height: 1rem; background: var(--surface-sunken); border: var(--border-w) solid var(--line); border-radius: var(--radius-xs); overflow: hidden; }
  .fill { display: block; height: 100%; }
  .fill.old { width: 100%; background: repeating-linear-gradient(-45deg, var(--tone-neutral-solid) 0 2px, transparent 2px 6px); }
  .fill.new { width: 4.3%; min-width: 3px; background: var(--accent); }
  .weight figcaption { font-size: var(--text-md); color: var(--ink-subtle); }

  .flow { display: grid; gap: 0; padding: 0; margin-top: var(--space-2); list-style: none; }
  .flow li { position: relative; display: grid; gap: var(--space-1); padding: 0 0 var(--space-5) var(--space-8); }
  .flow li::before { content: ''; position: absolute; left: 0; top: 0.3em; width: 0.875rem; height: 0.875rem; background: var(--tone-ok-solid); border-radius: var(--radius-xs); }
  .flow li::after { content: ''; position: absolute; left: calc(0.4375rem - 0.75px); top: 1.5em; bottom: 0.2em; border-left: 1.5px dashed var(--line-strong); }
  .flow li:last-child { padding-bottom: 0; }
  .flow li:last-child::after { display: none; }
  .flow h3 { font-size: var(--text-lg); line-height: var(--leading-snug); }
  .story .flow p { font-size: var(--text-base); }

  .decisions { margin: var(--space-2) 0 0; background: var(--surface-raised); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); overflow: hidden; }
  .decisions figcaption { display: flex; justify-content: space-between; gap: var(--space-3); padding: var(--space-2) var(--space-4); font-size: var(--text-sm); font-weight: var(--weight-medium); color: var(--ink-muted); background: var(--surface-sunken); border-bottom: var(--border-w) solid var(--line); }
  .decisions .tag { font-weight: var(--weight-regular); color: var(--ink-subtle); }
  .decisions ul { padding: 0; list-style: none; }
  .decisions li { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: var(--space-1-5) var(--space-3); padding: var(--space-3) var(--space-4); border-bottom: var(--border-w) solid var(--line); }
  .decisions li:last-child { border-bottom: 0; }
  .decisions .title { font-family: var(--font-mono); font-size: var(--text-sm); overflow-wrap: anywhere; }
  .decisions .size { font-size: var(--text-sm); color: var(--ink-muted); }
  .decisions .badges { display: flex; flex-wrap: wrap; gap: var(--space-1); }
  .decisions .why { grid-column: 1 / -1; font-size: var(--text-md); }

  .bay { display: grid; gap: var(--space-3); margin: var(--space-2) 0 0; padding: var(--space-5); background: var(--surface-raised); border: var(--border-w) solid var(--line); border-radius: var(--radius-lg); }
  .bay figcaption { font-size: var(--text-md); color: var(--ink-subtle); }
  .bay :global(.grid .cell) { --cell: 1.5rem; }
  @media (prefers-reduced-motion: no-preference) {
    .bay.checked :global(.grid .cell) { animation: check 900ms var(--ease-out) both; }
    .bay.checked :global(.grid .cell:nth-child(1)) { animation-delay: 0ms; }
    .bay.checked :global(.grid .cell:nth-child(2)) { animation-delay: 70ms; }
    .bay.checked :global(.grid .cell:nth-child(3)) { animation-delay: 140ms; }
    .bay.checked :global(.grid .cell:nth-child(4)) { animation-delay: 210ms; }
    .bay.checked :global(.grid .cell:nth-child(5)) { animation-delay: 280ms; }
    .bay.checked :global(.grid .cell:nth-child(6)) { animation-delay: 350ms; }
    .bay.checked :global(.grid .cell:nth-child(7)) { animation-delay: 420ms; }
    .bay.checked :global(.grid .cell:nth-child(8)) { animation-delay: 490ms; }
    .bay.checked :global(.grid .cell:nth-child(9)) { animation-delay: 560ms; }
    .bay.checked :global(.grid .cell:nth-child(10)) { animation-delay: 630ms; }
    .bay.checked :global(.grid .cell:nth-child(11)) { animation-delay: 700ms; }
    .bay.checked :global(.grid .cell:nth-child(12)) { animation-delay: 770ms; }
  }
  @keyframes check {
    0% { outline: 2px solid transparent; outline-offset: 4px; }
    35% { outline: 2px solid var(--accent); outline-offset: 2px; }
    100% { outline: 2px solid transparent; outline-offset: 1px; }
  }

  .tools { display: grid; gap: 0; margin: var(--space-2) 0 0; border-top: var(--border-w) solid var(--line); }
  .tools div { display: grid; gap: var(--space-1); padding: var(--space-4) 0; border-bottom: var(--border-w) solid var(--line); }
  @media (width >= 48rem) { .tools div { grid-template-columns: 13rem 1fr; gap: var(--space-6); } }
  .tools dt { font-weight: var(--weight-semibold); }
  .tools dd { margin: 0; color: var(--ink-muted); }

  .table th { font-weight: var(--weight-medium); color: var(--ink-muted); width: 45%; }

  .status { padding: var(--space-4) var(--space-5); background: var(--tone-warn-tint); border: var(--border-w) solid var(--tone-warn-line); border-radius: var(--radius-lg); }
  .story .status p { color: var(--ink); font-size: var(--text-base); }

  .closing { margin-top: var(--space-16); background: var(--shell-bg); color: var(--shell-ink); }
  .closing-inner { display: grid; gap: var(--space-4); justify-items: start; padding-block: var(--space-16); }
  .closing h2 { font-size: var(--text-headline); letter-spacing: -0.02em; }
  .closing p { color: var(--shell-ink-muted); font-size: var(--text-lg); }
</style>
