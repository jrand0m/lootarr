// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Text taken verbatim from the deployment samples at build time.
// The samples are the single source: `just release pins` moves them, and the site follows.
import nasComposeRaw from '../../../deploy/nas/compose.yml?raw';
import composeConfigRaw from '../../../deploy/compose/lootarr.yml?raw';

/** The release a sample pins, from its image reference (`…/lootarr:vX.Y.Z`). */
export function pinnedVersion(sample: string): string {
  const m = /ghcr\.io\/jrand0m\/[a-z]+:v(\d+\.\d+\.\d+)\b/.exec(sample);
  if (!m) throw new Error('the sample does not reference a pinned release image');
  return m[1];
}

export const nasCompose = nasComposeRaw;
/** A minimal working config file: TMDB, one Torznab indexer, qBittorrent. */
export const composeConfig = composeConfigRaw;
export const version = pinnedVersion(nasComposeRaw);
export const tag = `v${version}`;
export const image = `ghcr.io/jrand0m/lootarr:${tag}`;
export const repo = 'https://github.com/jrand0m/lootarr';
export const raw = 'https://raw.githubusercontent.com/jrand0m/lootarr/master';

/** Link to a file or folder in the repository. */
export const source = (path: string) => `${repo}/${path.endsWith('/') ? 'tree' : 'blob'}/master/${path.replace(/\/$/, '')}`;
