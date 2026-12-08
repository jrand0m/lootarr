// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Fills the HTML shell (index.html) with one rendered page.
export function fill(shell, page) {
  return shell
    .replace('<!--head-->', page.head)
    .replace('<!--page-->', page.path)
    .replace('<!--app-->', page.html);
}
