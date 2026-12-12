// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// The parse tester's logic: what a release title reading knows and does not know, and how the
// title scores in each quality profile, with the same rule the server's engine uses (the shared
// fixture of the server's tests pins the two together).
import type { FormatTestResult, ProfileDoc } from './api/types';
import type { ProfileScore } from '../lib/components/organisms/ProfileScoreTable/ProfileScoreTable.svelte';
import { href } from '../lib/route/hash';

/** A quality the title was read as: `{id, name, source, tier, rank}`. */
export interface QualityRef { id: string; name: string; source?: string; tier?: number; rank?: number }

/** One title as the format test answers it, with its quality and music reading when known. */
export interface TitleReading extends FormatTestResult {
  quality?: QualityRef;
  audioQuality?: QualityRef;
  music?: Record<string, unknown> & { artist: string; album: string };
}

/** The most titles one test takes. */
export const MaxTitles = 50;

/** The profile's quality for a reading, when the title names one: music profiles score the audio quality. */
function qualityFor(r: TitleReading, p: ProfileDoc): string | undefined {
  return (p.kinds.includes('music') ? r.audioQuality : r.quality)?.id;
}

/** The place of a quality in the profile's ladder; -1 when the profile does not allow it or there is none. */
const rankOf = (p: ProfileDoc, id: string | undefined) => p.groups.findIndex((g) => (g.qualities as (string | undefined)[]).includes(id));

/** The format scores a profile gives. */
const scoresOf = ({ formats = [] }: ProfileDoc) => formats;

/** How one title scores in each profile: matched formats, total, quality allowed, cutoff met. */
export function profileScores(r: TitleReading, profiles: ProfileDoc[]): ProfileScore[] {
  const matched = new Map(r.formats.filter((f) => f.matched).map((f) => [f.key, f.name]));
  return profiles.map((p) => {
    const hits = scoresOf(p).filter((s) => matched.has(s.format));
    const total = hits.reduce((n, s) => n + s.score, 0);
    const rank = rankOf(p, qualityFor(r, p));
    const allowed = rank >= 0;
    return {
      key: p.key, profile: p.name, formats: hits.map((s) => ({ name: matched.get(s.format)!, score: s.score })), total,
      rejected: hits.some((s) => s.reject), belowMinimum: total < p.minFormatScore, allowed,
      meetsCutoff: allowed && rank >= rankOf(p, p.cutoff) && total >= p.cutoffFormatScore,
    };
  });
}

/** The profiles a title is scored in: music profiles for an album reading, video profiles for any other title. */
export function profilesFor(r: TitleReading, profiles: ProfileDoc[]): ProfileDoc[] {
  const music = Boolean(r.music || (r.audioQuality && !r.quality));
  return profiles.filter((p) => (music ? p.kinds.includes('music') : p.kinds.some((k) => k === 'movie' || k === 'tv')));
}

/** One custom format's result for a title: matched or not, with how many of its conditions match. */
export interface FormatCheck { key: string; name: string; matched: boolean; detail: string }

/** Each format's result for a title, in catalogue order. */
export function formatChecks(r: TitleReading): FormatCheck[] {
  return r.formats.map((f) => {
    const hits = f.conditions.filter(Boolean).length;
    const n = f.conditions.length;
    return { key: f.key, name: f.name, matched: f.matched, detail: `${hits} of ${n} ${n === 1 ? 'condition matches' : 'conditions match'}` };
  });
}

/** One field of a reading: "Year" 2026. */
export interface ReadField { key: string; label: string; value: string }

const labels: Record<string, string> = {
  title: 'Title', year: 'Year', resolution: 'Resolution', source: 'Source', codec: 'Codec', dvProfile: 'Dolby Vision profile',
  threeD: '3D', disc: 'Disc', audio: 'Audio', atmos: 'Atmos', channels: 'Channels', group: 'Release group', proper: 'Proper',
  repack: 'Repack', version: 'Version', edition: 'Edition', episode: 'Episode', hdr: 'HDR', languages: 'Languages',
  quality: 'Quality', audioQuality: 'Audio quality', artist: 'Artist', album: 'Album', format: 'Format', bitrate: 'Bitrate',
  vbr: 'VBR', bitDepth: 'Bit depth', discography: 'Discography',
};
const skip = new Set(['raw', 'titles']);
const pad = (n: number) => String(n).padStart(2, '0');
const labelOf = (key: string): string => (Object.hasOwn(labels, key) ? labels[key] : key);

/** A field's value: known (string), unknown (undefined) or a false flag, left out (null). */
type Value = string | null | undefined;
/** One field of a reading with its value. */
type Field = { key: string; label: string; value: Value };
/** A value the title may or may not say. */
type Read = { known: boolean; value: unknown };
/** The episodes a title names. */
type Episode = { kind: string; seasons?: number[]; episodes?: number[] };

/** A field's value in words. */
function read(v: unknown): Value {
  if (Array.isArray(v)) return v.length ? v.join(', ') : undefined;
  if (v && typeof v === 'object') return 'known' in v ? readValue(v as Read) : episode(v as Episode);
  return scalar(v);
}

const readValue = (f: Read): Value => (f.known ? String(f.value) : undefined);

/** A flag in words ("Yes"; a false flag is left out), or text and numbers as they are. */
function scalar(v: unknown): Value {
  if (typeof v === 'boolean') return v ? 'Yes' : null;
  if (v === '' || v == null) return undefined;
  return String(v);
}

/** The seasons and episodes a title names ("S02 E03, E04"), or its kind alone; nothing when it names none. */
function episode({ kind, seasons = [], episodes = [] }: Episode): string | null {
  if (!kind) return null;
  const named = [seasons.map((n) => `S${pad(n)}`).join(', '), episodes.map((n) => `E${pad(n)}`).join(', ')];
  return named.filter(Boolean).join(' ') || kind;
}

/** The quality the title is read as: the audio quality of an album, the video quality of any other title. */
function qualityField(r: TitleReading): Field {
  return r.audioQuality || r.music
    ? { key: 'audioQuality', label: labels.audioQuality, value: r.audioQuality?.name }
    : { key: 'quality', label: labels.quality, value: r.quality?.name };
}

/** An album reading's fields; its release group is the music group. */
function musicFields(music: Record<string, unknown>): Field[] {
  return Object.entries(music).map(([k, v]) => ({ key: `music.${k}`, label: k === 'group' ? 'Music group' : labelOf(k), value: read(v) }));
}

/** Every field of a reading with its value, in reading order. */
function fieldsOf(r: TitleReading): Field[] {
  const parsed = Object.entries(r.parsed).filter(([k]) => !skip.has(k)).map(([k, v]) => ({ key: k, label: labelOf(k), value: read(v) }));
  return [...parsed, qualityField(r), ...musicFields({ ...r.music })];
}

/** What the title says, in reading order. */
export function knownFields(r: TitleReading): ReadField[] {
  return fieldsOf(r).filter((f): f is ReadField => typeof f.value === 'string');
}

/** The names of the fields the title does not say. */
export function unknownFields(r: TitleReading): string[] {
  return fieldsOf(r).filter((f) => f.value === undefined).map((f) => f.label);
}

/** The titles of the input, one per line, blank lines left out, at most fifty. */
export function splitTitles(text: string): string[] {
  return text.split('\n').map((t) => t.trim()).filter(Boolean).slice(0, MaxTitles);
}

/** The title the page link names (`?title=`). */
export const titleParam = (params: URLSearchParams): string => params.get('title') ?? '';

/** The page link with the first title of the input. */
export function withTitleParam(params: URLSearchParams, text: string): URLSearchParams {
  const out = new URLSearchParams(params);
  const first = splitTitles(text)[0];
  if (first) out.set('title', first); else out.delete('title');
  return out;
}

/** The parse tester's link for one release title ("Show parse"). */
export const parseLink = (title: string): string => href('/search/parse', { title });
