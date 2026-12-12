// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Settings › download clients, connections and metadata: the pure view logic
// shared by those sections. Plugin manifests become the add and edit forms,
// rows become table cells, refused saves become field messages or the failed
// test that "Save anyway" can overrule.
import type { FieldMeta, FormValues, SchemaField, SettingsSchema } from '../../../lib/forms/schema';
import { formatBytes } from '../../../lib/format/quantity';
import type { MediaKind } from '../../../lib/tokens';
import type { DownloaderView, IntegrationInput, IntegrationRow, IntegrationSection, IntegrationTest, PluginManifest } from '../../api/types';
import { keyPattern } from './indexers';
import { toSchema } from './plugin-form';

/** The plugin kinds each section holds. */
export const sectionKinds: Record<IntegrationSection, string[]> = {
  downloadClients: ['downloader'], notifications: ['notifier'], mediaServers: ['mediaserver'], metadata: ['metadata'], chatbots: ['chatbot'],
};

/** Event groups a notification connection can receive, with their plain names. */
export const notificationGroups: { id: string; label: string }[] = [
  { id: 'grab', label: 'Grabbed' }, { id: 'import', label: 'Imported' }, { id: 'upgrade', label: 'Upgraded' },
  { id: 'rename', label: 'Renamed' }, { id: 'delete', label: 'Files deleted' }, { id: 'itemAdded', label: 'Added to the library' },
  { id: 'itemDeleted', label: 'Removed from the library' }, { id: 'downloadFailed', label: 'Download failed' },
  { id: 'importFailed', label: 'Import failed' }, { id: 'manualAction', label: 'Needs you' }, { id: 'health', label: 'Health' },
  { id: 'automation', label: 'Automation' }, { id: 'config', label: 'Configuration' },
];

/** What a notification connection receives when it names no groups. */
export const defaultGroups = ['grab', 'import', 'upgrade', 'downloadFailed', 'importFailed', 'manualAction'];

/** The groups a notifier receives: its own, else the defaults. */
export function receives(row: IntegrationRow): string[] {
  const on = row.settings.on as string[] | undefined;
  return on?.length ? on : defaultGroups;
}

/** Plain names of the groups a notifier receives: "Grabbed, Imported". */
export const receivesText = (row: IntegrationRow) =>
  receives(row).map((g) => notificationGroups.find((x) => x.id === g)?.label ?? g).join(', ');

export interface PluginChoice { value: string; label: string }

/** The plugins a section can add, by name. */
export function pluginChoices(manifests: PluginManifest[], section: IntegrationSection): PluginChoice[] {
  return manifests.filter((m) => sectionKinds[section].includes(m.kind))
    .map((m) => ({ value: m.id, label: m.name }))
    .sort((a, b) => a.label.localeCompare(b.label));
}

/** Fields every connection of a section has besides the plugin's own. */
function sectionFields(section: IntegrationSection): SchemaField[] {
  if (section !== 'notifications') return [];
  return [
    { key: 'on', type: 'multiselect', label: 'Receives', help: 'Leave empty for grabs, imports, upgrades, failures and anything that needs you.',
      options: notificationGroups.map((g) => ({ value: g.id, label: g.label })) },
    { key: 'template.title', type: 'text', label: 'Title template', mono: true, help: 'Leave empty for the built-in title.' },
    { key: 'template.body', type: 'text', label: 'Message template', mono: true, help: 'Leave empty for the built-in text.' },
  ];
}

/** The add form: key, name, the plugin's settings, then the section's own fields. */
export function addSchema(m: PluginManifest, section: IntegrationSection): SettingsSchema {
  const s = toSchema(m);
  return {
    fields: [
      { key: 'key', type: 'text', label: 'Key', required: true, mono: true, validation: { pattern: keyPattern, patternMessage: 'Lower-case letters and digits, starting with a letter.' },
        help: 'Stable id used in links and config keys. It cannot change later.' },
      ...s.fields, ...sectionFields(section),
    ],
  };
}

/** Values of a row in the form's flat shape: nested settings become "template.title". */
function flatten(settings: Record<string, unknown>): FormValues {
  const out: FormValues = {};
  for (const [k, v] of Object.entries(settings)) {
    if (k === 'template' && v && typeof v === 'object') {
      for (const [sk, sv] of Object.entries(v as Record<string, unknown>)) out[`template.${sk}`] = sv;
    } else out[k] = v;
  }
  return out;
}

/** Form values back in the settings' shape: "template.title" nests under template. */
function nest(v: FormValues): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const [k, val] of Object.entries(v)) {
    const [head, tail] = k.split('.', 2);
    if (tail === undefined) out[k] = val;
    else out[head] = { ...(out[head] as Record<string, unknown> | undefined), [tail]: val };
  }
  return out;
}

/** Form values of the add form as a create request. */
export function toInput(plugin: string, v: FormValues): IntegrationInput {
  const { key, name, ...settings } = v;
  return { key: String(key ?? ''), plugin, name: name ? String(name) : undefined, settings: nest(settings) };
}

/** Changed values of the edit form as an edit request; untouched secrets keep their stored value. */
export function toEdit(v: FormValues): IntegrationInput {
  const { name, ...settings } = v;
  const out: IntegrationInput = {};
  if (name !== undefined) out.name = String(name);
  if (Object.keys(settings).length) out.settings = nest(settings);
  return out;
}

/** Schema, values and meta to edit a row; config rows are locked to their config keys. */
export function editView(row: IntegrationRow, m: PluginManifest): { schema: SettingsSchema; values: FormValues; meta: Record<string, FieldMeta> } {
  const schema: SettingsSchema = { fields: [...toSchema(m).fields, ...sectionFields(row.section)] };
  const values: FormValues = { name: row.name, ...flatten(row.settings) };
  const meta: Record<string, FieldMeta> = {};
  const config = row.source === 'config';
  for (const f of schema.fields) {
    const m: FieldMeta = {};
    if (config) m.managed = `${row.section}.${row.key}.${f.key}`;
    if (row.secretsSet.includes(f.key)) m.isSet = true;
    if (Object.keys(m).length) meta[f.key] = m;
  }
  return { schema, values, meta };
}

/** Health shown for a row: a stored entry that no longer loads, switched off, else its health. */
export const rowStatus = (row: IntegrationRow): string | undefined => (row.problem ? 'failing' : row.enabled ? row.health?.status : 'disabled');

/** True when a row needs the owner: it no longer loads or its health is failing. */
export const rowAttention = (row: IntegrationRow) => !!row.problem || (row.enabled && (row.health?.status === 'failing' || row.health?.status === 'action_needed'));

/** Where a row comes from, as the Source column says it. */
export const sourceText = (row: IntegrationRow) => (row.source === 'config' ? 'Config' : 'Web UI');

/** Counts and attention per settings section, for the sidebar. */
export interface SectionTally { count: number; attention: boolean }

export function tally(rows: IntegrationRow[], sections: IntegrationSection[]): SectionTally {
  const mine = rows.filter((r) => sections.includes(r.section));
  return { count: mine.length, attention: mine.some(rowAttention) };
}

/** A refused save: field messages, or the failed connection test. */
export interface Refusal { fields?: Record<string, string>; test?: IntegrationTest; message?: string }

/** The editor's step: filling the form, or asking whether to save although the test failed. */
export type SaveStep =
  | { step: 'form'; test?: IntegrationTest }
  | { step: 'confirm'; input: IntegrationInput; test: IntegrationTest }
  | { step: 'done' };

/** The next step after a save attempt with `input` answered `r`. */
export function afterSave(input: IntegrationInput, r: Refusal | void): SaveStep {
  if (!r) return { step: 'done' };
  if (r.test && !input.saveAnyway) return { step: 'confirm', input, test: r.test };
  return { step: 'form', test: r.test };
}

/** The same request, now kept although its test failed. */
export const anyway = (input: IntegrationInput): IntegrationInput => ({ ...input, saveAnyway: true });

/** Delete refused because the client still has downloads: "3 downloads still use this client." */
export function inUseText(downloads: number): string {
  const n = downloads === 1 ? 'One download still uses' : `${downloads} downloads still use`;
  return `${n} this client. Disable it instead, or wait until they finish.`;
}

/** The section page of a row: download clients and metadata by key, connections by section and key. */
export function rowHref(row: Pick<IntegrationRow, 'section' | 'key'>): string {
  switch (row.section) {
    case 'downloadClients': return `#/settings/download-clients/${encodeURIComponent(row.key)}`;
    case 'metadata': return `#/settings/metadata/${encodeURIComponent(row.key)}`;
    default: return `#/settings/connections/${row.section}.${encodeURIComponent(row.key)}`;
  }
}

/** The pages of the objects added in the web UI, by "section.key": each opens in its own section. */
export function webUiPages(rows: Pick<IntegrationRow, 'section' | 'key' | 'source'>[], indexers: { key: string; source: string }[]): Map<string, string> {
  const pages = new Map<string, string>();
  for (const r of rows) if (r.source === 'ui') pages.set(`${r.section}.${r.key}`, rowHref(r));
  for (const i of indexers) if (i.source === 'ui') pages.set(`indexers.${i.key}`, '#/settings/indexers');
  return pages;
}

/** The client's version as it reports it; "—" while it cannot be reached. */
export const versionText = (c?: DownloaderView) => c?.stats?.version || '—';

/** Free space at the client's save path; "—" when unknown or unreachable. */
export function freeText(c?: DownloaderView): string {
  const free = c?.stats?.freeSpace;
  return free === undefined || free < 0 ? '—' : formatBytes(free);
}

const kindNames: Record<MediaKind, string> = { tv: 'TV', movie: 'Movies', music: 'Music', book: 'Books' };

/** The category the client files each enabled kind under: "TV: tv-lootarr". */
export function categoryLines(row: IntegrationRow, kinds: MediaKind[]): string[] {
  const cats = (row.settings.categories ?? {}) as Record<string, string>;
  return kinds.filter((k) => cats[k]).map((k) => `${kindNames[k]}: ${cats[k]}`);
}

/** The event matrix of a notifier: one "send" cell per group it receives. */
export function groupMatrix(row: IntegrationRow): Record<string, Record<string, boolean>> {
  const on = new Set(receives(row));
  return Object.fromEntries(notificationGroups.map((g) => [g.id, { send: on.has(g.id) }]));
}

/** The groups a matrix sends, in the groups' order. */
export const groupsOf = (m: Record<string, Record<string, boolean | string>>) => notificationGroups.filter((g) => m[g.id]?.send === true).map((g) => g.id);

/** A connection page id ("notifications.phone") as its section and key. */
export function connectionRef(id: string): { section: IntegrationSection; key: string } | undefined {
  const m = /^(notifications|mediaServers|chatbots)\.(.+)$/.exec(id);
  return m ? { section: m[1] as IntegrationSection, key: m[2] } : undefined;
}
