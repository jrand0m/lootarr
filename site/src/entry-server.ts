import { render as renderSvelte } from 'svelte/server';
import Root from './Root.svelte';
import { notFound, routeFor, routes } from './routes';
import { sitePath } from './lib/paths';
import { pages } from './pages/server';

export const paths = [...routes.map((r) => r.path), notFound.path];

export function render(url: string) {
  const path = sitePath(url);
  const route = routeFor(path);
  const out = renderSvelte(Root, { props: { path: route.path, page: pages[route.path] } });
  return { status: route === notFound && path !== notFound.path ? 404 : 200, path: route.path, head: out.head, html: out.body };
}
