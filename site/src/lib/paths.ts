// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Site-internal links honour the base path the site is published under (Pages: /lootarr/).
const base = import.meta.env.BASE_URL.replace(/\/?$/, '/');

export function href(path: string): string {
  return base + path.replace(/^\//, '');
}

/** The site path of a request URL, without the base path: "/docs/install/". */
export function sitePath(url: string): string {
  const p = url.split(/[?#]/)[0];
  const rest = p.startsWith(base) ? p.slice(base.length - 1) : p;
  return rest.endsWith('/') ? rest : `${rest}/`;
}
