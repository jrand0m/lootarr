// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { mergeConfig, searchForWorkspaceRoot } from 'vite';
import type { StorybookConfig } from '@storybook/svelte-vite';
import { chatSources, repo } from './chat-sources';

const config: StorybookConfig = {
  stories: ['../src/**/*.stories.@(ts|svelte)', '../src/**/*.mdx'],
  addons: ['@storybook/addon-docs', '@storybook/addon-a11y'],
  storySorts: [{ order: ['Foundations', 'Atoms', 'Molecules', 'Organisms', 'Templates', 'Pages'] }],
  framework: { name: '@storybook/svelte-vite', options: {} },
  core: { disableTelemetry: true },
  // The "Telegram messages" section reads the bot's vocabulary and its golden messages.
  viteFinal: (vite) =>
    mergeConfig(vite, {
      resolve: { alias: chatSources },
      server: { fs: { allow: [searchForWorkspaceRoot(process.cwd()), repo] } },
    }),
};
export default config;
