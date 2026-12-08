// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { fileURLToPath } from 'node:url';

// The repository root: the chat bot's vocabulary and rendered messages live beside the UI.
export const repo = fileURLToPath(new URL('../..', import.meta.url));

// Import names of the chat bot's vocabulary and of its golden messages. Storybook and the
// tests read them; the app never does.
export const chatSources = {
  '@chatmarks': `${repo}internal/chat/marks/marks.json`,
  '@chatfixtures': `${repo}internal/chat/testdata/messages`,
};
