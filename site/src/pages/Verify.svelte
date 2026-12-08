<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import Link from '../../../ui/src/lib/components/atoms/Link/Link.svelte';
  import Command from '../components/Command.svelte';
  import { image, source, tag } from '../lib/samples';

  const files = `sha256sum -c SHA256SUMS --ignore-missing          # macOS: shasum -a 256 -c SHA256SUMS --ignore-missing
gh attestation verify lootarr-linux-amd64.tar.gz --repo jrand0m/lootarr
gh attestation verify lootarr-linux-amd64.tar.gz --repo jrand0m/lootarr \\
  --predicate-type https://spdx.dev/Document/v2.3`;
  const img = `gh attestation verify oci://${image} --repo jrand0m/lootarr

cosign verify ${image} \\
  --certificate-identity-regexp '^https://github.com/jrand0m/lootarr/\\.github/workflows/release\\.yml@refs/tags/' \\
  --certificate-oidc-issuer https://token.actions.githubusercontent.com`;
  const running = `lootarr version --json
docker run --rm ${image} version --json`;
  const rebuild = `just verify release ${tag}       # rebuild from source and compare byte for byte`;
</script>

<p>Every release can be checked two ways: <strong>without rebuilding</strong>, the checksums, attestations and signature prove
  that a file or image came out of the repository's release workflow for a given tag; <strong>by rebuilding</strong>, the
  tagged source plus one command reproduces the published bytes, so you do not have to trust the workflow at all.</p>

<h2 id="contents">What a release contains</h2>
<ul>
  <li>Archives for Linux, macOS and Windows on amd64 and arm64, and <code>.deb</code>, <code>.rpm</code> and <code>.apk</code>
    packages.</li>
  <li>The multi-arch image <code>ghcr.io/jrand0m/lootarr:&lt;tag&gt;</code> for <code>linux/amd64</code> and
    <code>linux/arm64</code>, and a Helm chart.</li>
  <li>The official plugin modules and the signed plugin catalogue.</li>
  <li><code>SHA256SUMS</code>, an SPDX SBOM per archive, package, module and image platform, and a build-provenance attestation
    for each of them. The image also carries a keyless cosign signature.</li>
</ul>

<h2 id="files">Check a download</h2>
<p>Download an archive and <code>SHA256SUMS</code> from the release page, then check the file is listed, was built by the
  release workflow from the tagged commit, and carries its SBOM:</p>
<Command code={files} label="Verify an archive" />
<p>The output of <code>gh attestation verify</code> names the workflow, the tag and the commit: they must be
  <code>.github/workflows/release.yml</code>, the version you expect and that tag's commit.</p>

<h2 id="image">Check the image</h2>
<p>Verify the tag you run, or better, pin its digest:</p>
<Command code={img} label="Verify the container image" />

<h2 id="running">Check what is running</h2>
<p>A running binary reports the commit it was built from; the web UI shows the same under System › About.</p>
<Command code={running} label="Show the build of a binary" />

<h2 id="rebuild">Rebuild and compare</h2>
<p>Builds are reproducible: anyone can rebuild a tag and get the same bytes.</p>
<Command code={rebuild} label="Rebuild a release" />
<p><Link href={source('VERIFYING.md')} external>VERIFYING.md</Link> explains each step, including the rebuild with plain
  <code>docker</code> and no other tools, and what to do if a rebuild differs.</p>
