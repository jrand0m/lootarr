// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Settings sections the web UI ships, in sidebar order.
import type { SettingsSection } from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
import type { IntegrationRow } from '../../api/types';
import { tally, type SectionTally } from './integrations';

/** Counts and attention of the integration sections, when the screen knows them. */
export interface SectionTallies { downloadClients?: SectionTally; connections?: SectionTally; metadata?: SectionTally }

export const settingsSections = (instances?: number, t: SectionTallies = {}): SettingsSection[] => [
  { id: 'general', label: 'General', href: '#/settings/general' },
  { id: 'plugins', label: 'Plugins & integrations', href: '#/settings/plugins', count: instances },
  { id: 'indexers', label: 'Indexers', href: '#/settings/indexers' },
  { id: 'download-clients', label: 'Download clients', href: '#/settings/download-clients', ...t.downloadClients },
  { id: 'import', label: 'Import & naming', href: '#/settings/import' },
  { id: 'connections', label: 'Connections', href: '#/settings/connections', ...t.connections },
  { id: 'metadata', label: 'Metadata', href: '#/settings/metadata', ...t.metadata },
  { id: 'profiles', label: 'Profiles', href: '#/settings/profiles' },
  { id: 'custom-formats', label: 'Custom formats', href: '#/settings/custom-formats' },
  { id: 'automation', label: 'Automation', href: '#/settings/automation' },
  { id: 'configuration', label: 'Configuration', href: '#/settings/configuration' },
  { id: 'metadata-books', label: 'Book metadata', href: '#/settings/metadata/books' },
];

/** The sidebar tallies from every integration row. */
export const talliesOf = (rows: IntegrationRow[]): SectionTallies => ({
  downloadClients: tally(rows, ['downloadClients']),
  connections: tally(rows, ['notifications', 'mediaServers', 'chatbots']),
  metadata: tally(rows, ['metadata']),
});

/** How to change config for each source (one config source). */
export function changeHow(kind: string | undefined, path?: string): string {
  switch (kind) {
    case 'file': return `Edit ${path ?? 'the config file'}; lootarr picks up the change on its own.`;
    case 'args': return 'Change the --section.key=value arguments lootarr starts with, then restart it.';
    case 'env': return 'Change the LOOTARR_* environment variables, then restart lootarr.';
    default: return 'Write a config file (download the export below as a start), point --configFile at it, then restart lootarr.';
  }
}

export function sourceName(kind: string | undefined, path?: string): string {
  switch (kind) {
    case 'file': return path ? `the file ${path}` : 'the config file';
    case 'args': return 'command-line arguments';
    case 'env': return 'environment variables';
    default: return 'built-in defaults';
  }
}

/** The address chat messages link to (server.publicUrl), or how to set it. */
export function publicAddress(server: Record<string, string> | undefined): string {
  if (!server) return '—';
  return server['server.publicurl'] || 'Not set: chat messages carry no link (server.publicUrl)';
}
