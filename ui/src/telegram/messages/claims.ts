// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Which message types each story file of the "Telegram messages" section shows, keyed by the
// file's name. Every type the bot writes belongs to exactly one file.
import { fixturesOf, missingTypes } from '../fixtures';

export const claims = {
  Status: ['status'],
  DownloadCard: ['card', 'magnet'],
  Pickers: ['pick', 'confirm'],
  Priority: ['priority', 'rung'],
  Notifications: ['notify', 'offer'],
  Health: ['health'],
  Browse: ['results', 'item', 'season', 'episodes', 'artist', 'album', 'profile', 'added'],
  Other: ['remove', 'pairing', 'help', 'error'],
  Cleanup: ['cleanup'],
  Progress: ['progress'],
} as const satisfies Record<string, readonly string[]>;

/** The golden messages of the types, and the types the bot has not written yet. */
export function claimed(types: readonly string[]) {
  return { fixtures: fixturesOf(...types), missing: missingTypes(types) };
}
