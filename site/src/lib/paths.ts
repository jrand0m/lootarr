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
