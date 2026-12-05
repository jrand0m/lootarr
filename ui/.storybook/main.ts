import type { StorybookConfig } from '@storybook/svelte-vite';

const config: StorybookConfig = {
  stories: ['../src/**/*.stories.@(ts|svelte)', '../src/**/*.mdx'],
  addons: ['@storybook/addon-docs', '@storybook/addon-a11y'],
  storySorts: [{ order: ['Foundations', 'Atoms', 'Molecules', 'Organisms', 'Templates', 'Pages'] }],
  framework: { name: '@storybook/svelte-vite', options: {} },
  core: { disableTelemetry: true },
};
export default config;
