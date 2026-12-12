// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Settings › Configuration: the pure view logic. The config status as
// property rows, the export's file name and the variables it needs.
import type { Property } from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
import type { ConfigStatus } from '../../api/types';
import { changeHow, sourceName } from './sections';

const reasons: Record<string, string> = {
  start: 'at start', 'file-changed': 'after the file changed', invalid: 'the file has an error', missing: 'the file is missing',
};

/** "Applied after the file changed" or "Not applied: the file has an error". */
export function applyText(s: ConfigStatus): string | undefined {
  const a = s.lastApply;
  if (!a) return undefined;
  const why = reasons[a.detail.reason] ?? a.detail.reason;
  return a.outcome === 'applied' ? `Applied ${why}` : `Not applied: ${why}; lootarr keeps the last good configuration`;
}

/** Source, path, last apply and how to change, as property rows. */
export function statusItems(s: ConfigStatus): Property[] {
  const items: Property[] = [{ key: 'source', label: 'Comes from', value: sourceName(s.source.kind, s.source.path) }];
  if (s.source.path) items.push({ key: 'path', label: 'File', value: s.source.path, mono: true, copy: true });
  if (s.lastApply) items.push({ key: 'lastApply', label: 'Last apply', value: applyText(s), custom: true });
  items.push({ key: 'how', label: 'To change it', value: changeHow(s.source.kind, s.source.path) });
  return items;
}

/** True when nothing is set: lootarr runs on built-in defaults. */
export const onDefaults = (s: ConfigStatus) => !s.source.kind || s.source.kind === 'defaults';

export type ExportFormat = 'yaml' | 'env';

/** The file the export downloads as. */
export const exportName = (f: ExportFormat) => (f === 'yaml' ? 'lootarr.yaml' : 'lootarr.env');

/** The environment variables an export references, once each, in order. */
export function requiredVars(text: string): string[] {
  return [...new Set([...text.matchAll(/\$\{env:([A-Za-z_][A-Za-z0-9_]*)\}/g)].map((m) => m[1]))];
}
