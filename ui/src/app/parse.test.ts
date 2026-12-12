// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import fixture from '../../../internal/profiles/testdata/profile-scores.json';
import { MaxTitles, formatChecks, parseLink, knownFields, profileScores, profilesFor, splitTitles, titleParam, unknownFields, withTitleParam, type TitleReading } from './parse';
import type { ProfileDoc } from './api/types';
import { titleReadings } from '../lib/storybook/search-fixtures';

const profiles = fixture.profiles as unknown as ProfileDoc[];
const results = fixture.results as unknown as TitleReading[];

describe('profileScores', () => {
  it('scores every title in every profile as the server engine does', () => {
    const byTitle = new Map(results.map((r) => [r.title, r]));
    const got = fixture.expected.map((e) => {
      const s = profileScores(byTitle.get(e.title)!, profiles).find((x) => x.key === e.profile)!;
      return { title: e.title, profile: e.profile, total: s.total, rejected: s.rejected, belowMinimum: s.belowMinimum, allowed: s.allowed, meetsCutoff: s.meetsCutoff };
    });
    expect(got).toEqual(fixture.expected);
    expect(fixture.expected.length).toBeGreaterThan(600);
  });

  it('lists the matched formats of a profile with their scores', () => {
    const [hd] = profileScores(titleReadings[0], [{ key: 'hd', name: 'HD', kinds: ['movie'], groups: [{ qualities: ['webdl-1080p'] }], cutoff: 'webdl-1080p', upgrades: true,
      formats: [{ format: 'web', score: 25 }, { format: 'hdr', score: 40 }], minFormatScore: 0, cutoffFormatScore: 0 }]);
    expect(hd).toEqual({ key: 'hd', profile: 'HD', formats: [{ name: 'Web', score: 25 }], total: 25, rejected: false, belowMinimum: false, allowed: true, meetsCutoff: true });
  });

  it('allows no quality when the title names none, and scores nothing in a profile without format scores', () => {
    const plain = { key: 'p', name: 'P', kinds: ['movie'], groups: [{ qualities: ['webdl-1080p'] }], cutoff: 'webdl-1080p', upgrades: true, minFormatScore: 0, cutoffFormatScore: 0 } as ProfileDoc;
    const music = { ...plain, key: 'm', kinds: ['music'], groups: [{ qualities: ['flac-24'] }], cutoff: 'flac-24' } as ProfileDoc;
    const [p, m] = profileScores({ ...titleReadings[0], quality: undefined }, [plain, music]);
    expect([p.formats, p.total, p.allowed, p.meetsCutoff, m.allowed]).toEqual([[], 0, false, false, false]);
    expect(profileScores(titleReadings[2], [music])[0].allowed).toBe(true);
  });
});

describe('profilesFor', () => {
  const docs = [{ key: 'v', kinds: ['movie', 'tv'] }, { key: 'm', kinds: ['music'] }, { key: 'b', kinds: ['book'] }] as unknown as ProfileDoc[];
  it('scores a music reading in music profiles and any other title in the video ones', () => {
    expect(profilesFor(titleReadings[2], docs).map((p) => p.key)).toEqual(['m']);
    expect(profilesFor(titleReadings[0], docs).map((p) => p.key)).toEqual(['v']);
    expect(profilesFor({ ...titleReadings[0], quality: undefined }, docs).map((p) => p.key)).toEqual(['v']);
    expect(profilesFor({ ...titleReadings[2], audioQuality: undefined }, docs).map((p) => p.key)).toEqual(['m']);
    expect(profilesFor({ ...titleReadings[2], music: undefined }, docs).map((p) => p.key)).toEqual(['m']);
    expect(profilesFor({ ...titleReadings[0], audioQuality: titleReadings[2].audioQuality }, docs).map((p) => p.key)).toEqual(['v']);
  });
});

describe('formatChecks', () => {
  it('says which formats match and how many of their conditions do', () => {
    expect(formatChecks(titleReadings[1])).toEqual([
      { key: 'web', name: 'Web', matched: true, detail: '1 of 1 condition matches' },
      { key: 'hdr', name: 'HDR', matched: true, detail: '2 of 2 conditions match' },
      { key: 'nogroup', name: 'No Group', matched: false, detail: '0 of 1 condition matches' },
    ]);
  });
});

describe('reading fields', () => {
  it('splits a video reading into what was read and what was not', () => {
    const known = knownFields(titleReadings[0]);
    expect(known.find((f) => f.key === 'quality')!.value).toBe('WEBDL-1080p');
    expect(known.find((f) => f.key === 'year')!.value).toBe('2026');
    expect(known.find((f) => f.key === 'group')!.value).toBe('FLUX');
    expect(known.some((f) => f.key === 'proper')).toBe(false);
    expect(unknownFields(titleReadings[0])).toEqual(['Edition', 'Version']);
  });

  it('reads a music title as an album', () => {
    const known = knownFields(titleReadings[2]);
    expect(known.filter((f) => f.key.startsWith('music.')).map((f) => [f.label, f.value])).toEqual([
      ['Artist', 'Harbour Lights'], ['Album', 'Low Tide'], ['Year', '2019'], ['Format', 'flac'], ['Bit depth', '24']]);
    expect(known.find((f) => f.key === 'audioQuality')!.value).toBe('FLAC 24bit');
    expect(unknownFields(titleReadings[2])).toEqual(['Release group', 'Bitrate', 'VBR', 'Music group']);
  });

  it('reads lists, flags and episodes', () => {
    const r: TitleReading = { title: 'x', formats: [], parsed: { raw: 'x', title: 'X', titles: ['X'], hdr: ['hdr10', 'dv'], languages: [], atmos: true, episode: { kind: 'episode', seasons: [2], episodes: [3, 4] } } };
    expect(knownFields(r).map((f) => [f.key, f.value])).toEqual([['title', 'X'], ['hdr', 'hdr10, dv'], ['atmos', 'Yes'], ['episode', 'S02 E03, E04']]);
    expect(unknownFields(r)).toEqual(['Languages', 'Quality']);
  });

  it('leaves out what a title does not say and reads other values as they are', () => {
    const r: TitleReading = { title: 'x', formats: [], parsed: { title: '', episode: { kind: '' }, episodeTitle: 'Pilot', disc: 2, edition: null } };
    expect(knownFields(r).map((f) => [f.key, f.label, f.value])).toEqual([['episodeTitle', 'episodeTitle', 'Pilot'], ['disc', 'Disc', '2']]);
    expect(unknownFields(r)).toEqual(['Title', 'Edition', 'Quality']);
    expect(knownFields({ title: 'x', formats: [], parsed: { episode: { kind: 'daily' } } }).map((f) => f.value)).toEqual(['daily']);
  });

  it('names the audio quality of an album even when the title does not say it', () => {
    const r = { ...titleReadings[2], audioQuality: undefined };
    expect(unknownFields(r)).toContain('Audio quality');
    expect(knownFields(r).some((f) => f.key === 'quality' || f.key === 'audioQuality')).toBe(false);
  });
});

describe('titles', () => {
  it('takes up to fifty titles, one per line, blank lines left out', () => {
    expect(splitTitles(' a \n\n b\n   \nc')).toEqual(['a', 'b', 'c']);
    expect(splitTitles(Array.from({ length: 60 }, (_, i) => `t${i}`).join('\n'))).toHaveLength(MaxTitles);
  });

  it('keeps the first title in the page link', () => {
    expect(titleParam(new URLSearchParams('title=Dockside.2026'))).toBe('Dockside.2026');
    expect(titleParam(new URLSearchParams())).toBe('');
    expect(withTitleParam(new URLSearchParams('x=1'), 'first\nsecond').toString()).toBe('x=1&title=first');
    expect(withTitleParam(new URLSearchParams('title=a'), '  ').toString()).toBe('');
  });

  it('links a release title to the parse tester', () => {
    expect(parseLink('Dockside 2026 [FLAC]')).toBe('#/search/parse?title=Dockside+2026+%5BFLAC%5D');
  });
});
