// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Fixtures of the automation screens: the rules as the server lists them, their runs and
// actions, and the settings of the automation section.
import type { RuleRow, RuleRunRow } from '../components/organisms/RuleTable/RuleTable.svelte';

/** The fixed "now" of every automation story. */
export const automationNow = Date.parse('2026-06-01T12:00:00Z');
const ago = (min: number) => new Date(automationNow - min * 60_000).toISOString();
const ahead = (min: number) => new Date(automationNow + min * 60_000).toISOString();

export const ruleRows: RuleRow[] = [
  { id: 'recyclepurge', description: 'Deletes recycled files older than 7 days', mode: 'dry-run', source: 'default', cap: 100, reversible: false,
    nextRun: ahead(9 * 60), lastRun: { id: 41, mode: 'dry-run', status: 'finished', startedAt: ago(15 * 60), counts: { 'would-act': 3 } },
    acted24h: 0, runNow: { available: true } },
  { id: 'deadrelease', description: 'Gives up a torrent proven to have no seeders: removes it, blocklists the release and searches again',
    mode: 'live', source: 'stored', stored: { mode: 'live', used: true }, cap: 5, reversible: false, nextRun: ahead(35),
    lastRun: { id: 52, mode: 'live', status: 'finished', startedAt: ago(25), counts: { acted: 5, deferred: 1 } }, acted24h: 7,
    runNow: { available: true } },
  { id: 'itemdelete', description: 'Moves the files of a deleted item to the recycle area', mode: 'live', source: 'default', cap: 0, reversible: true,
    trigger: 'when an item is deleted with its files', lastRun: { id: 50, mode: 'live', status: 'finished', startedAt: ago(90), counts: { acted: 1 } },
    acted24h: 2, runNow: { available: false, reason: 'This rule runs when an item is deleted with its files; it has nothing to run on its own.' } },
  { id: 'upgradereplace', description: 'Moves the file an upgrade replaced to the recycle area', mode: 'live', source: 'default', cap: 0, reversible: true,
    trigger: 'when an upgrade replaces a library file', acted24h: 0,
    runNow: { available: false, reason: 'This rule runs when an upgrade replaces a library file; it has nothing to run on its own.' } },
  { id: 'peerfallback', description: 'Removes a dead download once a copy fetched from a peer is imported', mode: 'live', source: 'default', cap: 0,
    reversible: false, trigger: 'when a copy from a peer is imported', acted24h: 0,
    runNow: { available: false, reason: 'This rule runs when a copy from a peer is imported; it has nothing to run on its own.' } },
];

const managed = { key: 'automation.rules.deadrelease.mode', kind: 'file', file: '/config/lootarr.yml' };

/** deadrelease set to live in the config file, with an older choice made here. */
export const managedRuleRows: RuleRow[] = ruleRows.map((r) =>
  r.id === 'deadrelease' ? { ...r, source: 'config', managed, stored: { mode: 'dry-run', used: false } } : r);

/** recyclepurge switched off here. */
export const offRuleRows: RuleRow[] = ruleRows.map((r) =>
  r.id === 'recyclepurge'
    ? { ...r, mode: 'off', source: 'stored', stored: { mode: 'off', used: true },
      runNow: { available: false, reason: 'This rule is off; set it to dry-run or live to run it.' } }
    : r);

export const deadReleaseRuns: RuleRunRow[] = [
  { id: 52, mode: 'live', status: 'finished', startedAt: ago(25), counts: { acted: 5, deferred: 1 } },
  { id: 49, mode: 'live', status: 'interrupted', startedAt: ago(85), counts: {} },
  { id: 47, mode: 'dry-run', status: 'finished', startedAt: ago(145), counts: { 'would-act': 2 } },
  { id: 45, mode: 'dry-run', status: 'finished', startedAt: ago(205), counts: {} },
];

/** One action as the server lists it. */
export interface ActionFixture {
  id: number; runId: number; ruleId: string; mode: string; candidate: string; classification: string; status: string;
  evidence?: Record<string, unknown>; ops: string[]; undoAvailable: boolean; undoUntil?: string; reason: string;
  links: { download?: number; item?: string }; ruleKnown: boolean; createdAt: string; actedAt?: string; undoneAt?: string; error?: string;
}

const deadEvidence = (title: string, trials: number) => ({
  title, trials, scrapeSeeds: 0, hoursWithoutProgress: 72, lastProgress: ago(72 * 60), firstSeen: ago(96 * 60),
  limits: { trials: 4, hoursWithoutProgress: 48, scrapeSeeds: 0 },
});

export const actionRows: ActionFixture[] = [
  { id: 312, runId: 52, ruleId: 'deadrelease', mode: 'live', candidate: '88', classification: 'deferred', status: 'deferred',
    evidence: deadEvidence('Example.Movie.2019.1080p.WEB-DL', 5), ops: ['remove', 'blocklist', 'search'], undoAvailable: false,
    reason: "Left for the next run: this run's cap of 5 was reached", links: { download: 88 }, ruleKnown: true, createdAt: ago(25) },
  { id: 311, runId: 52, ruleId: 'deadrelease', mode: 'live', candidate: '87', classification: 'acted', status: 'acted',
    evidence: deadEvidence('Another.Show.S02E03.720p.HDTV', 4), ops: ['remove', 'blocklist', 'search'], undoAvailable: false,
    reason: 'Did: remove, blocklist, search', links: { download: 87 }, ruleKnown: true, createdAt: ago(25), actedAt: ago(25) },
  { id: 305, runId: 50, ruleId: 'itemdelete', mode: 'live', candidate: '/media/movies/Old Film (1999)/Old Film (1999).mkv', classification: 'acted',
    status: 'acted', evidence: { item: 'movie:12', quality: 'bluray-1080p' }, ops: ['move /media/movies/Old Film (1999)/Old Film (1999).mkv to the recycle area'],
    undoAvailable: true, undoUntil: ahead(30 * 24 * 60 - 90), reason: 'Did: move /media/movies/Old Film (1999)/Old Film (1999).mkv to the recycle area',
    links: { item: 'movie:12' }, ruleKnown: true, createdAt: ago(90), actedAt: ago(90) },
  { id: 290, runId: 41, ruleId: 'recyclepurge', mode: 'dry-run', candidate: '/media/movies/.lootarr-recycle/17/Gone (2001).mkv', classification: 'would-act',
    status: 'would-act', evidence: { recycledAt: ago(9 * 24 * 60), from: '/media/movies/Gone (2001)/Gone (2001).mkv', ageDays: 9, limits: { ageDays: 7 } },
    ops: ['delete /media/movies/.lootarr-recycle/17/Gone (2001).mkv'], undoAvailable: false,
    reason: 'Would do: delete /media/movies/.lootarr-recycle/17/Gone (2001).mkv', links: {}, ruleKnown: true, createdAt: ago(15 * 60) },
  { id: 120, runId: 9, ruleId: 'stalecleanup', mode: 'live', candidate: '12', classification: 'acted', status: 'acted', evidence: { download: 12 },
    ops: ['remove'], undoAvailable: false, reason: 'Did: remove', links: { download: 12 }, ruleKnown: false, createdAt: ago(20 * 24 * 60),
    actedAt: ago(20 * 24 * 60) },
];

/** The same itemdelete action once undone. */
export const undoneAction: ActionFixture = { ...actionRows[2], status: 'undone', undoAvailable: false, undoUntil: undefined,
  undoneAt: ago(5), reason: 'Undone on 1 June 2026 at 11:55 UTC' };

/** Many actions for paging. */
export function manyActions(n: number): ActionFixture[] {
  return Array.from({ length: n }, (_, i) => ({ ...actionRows[3], id: n - i, candidate: `/media/movies/.lootarr-recycle/${i}/file.mkv` }));
}

/** The settings of the automation section with their locks. */
export const automationLeaves = [
  { key: 'automation.rotation.mode', value: 'live', doc: 'off leaves the queue alone, dry-run logs what it would move, live moves torrents in the client queue.',
    managed: { key: 'automation.rotation.mode', kind: 'file', file: '/config/lootarr.yml' } },
  { key: 'automation.rotation.band', value: '10', doc: 'How many torrents the client downloads at once.' },
  { key: 'automation.rotation.probeShare', value: '0.1', doc: 'Part of the band kept for trials of waiting torrents.' },
  { key: 'automation.niceIndexing.enabled', value: 'true', doc: 'Off: monitoring starts no search.' },
  { key: 'automation.repeatedFailures.limit', value: '3', doc: 'How many failed downloads stop automatic grabs for an item.',
    managed: { key: 'automation.repeatedFailures.limit', kind: 'env', name: 'LOOTARR_AUTOMATION_REPEATEDFAILURES_LIMIT' } },
  { key: 'automation.priority.max', value: '3', doc: 'How many downloads may be prioritised at once.' },
];
