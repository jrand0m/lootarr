// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Theme: the OS decides by default; the toggle pins light or dark for this browser.
// index.html applies a pinned choice before first paint.
export type Theme = 'light' | 'dark';
const KEY = 'lootarr.site.theme';

export function currentTheme(root: HTMLElement = document.documentElement): Theme {
  const pinned = root.dataset.theme;
  if (pinned === 'light' || pinned === 'dark') return pinned;
  return matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
}

export function pinTheme(theme: Theme, root: HTMLElement = document.documentElement): void {
  root.dataset.theme = theme;
  try {
    localStorage.setItem(KEY, theme);
  } catch {
    /* storage blocked: the choice lasts for this page */
  }
}
