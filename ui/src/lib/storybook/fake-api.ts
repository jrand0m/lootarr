// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Story helper: an in-memory server for screen stories. The shipped screens talk to the real API
// client; this fetch answers it from fixtures, so a story shows the screen exactly as it ships,
// in any state: data, empty, still loading (`pending`) or failing (`fail(...)`).

const PENDING = Symbol('pending');
const FAIL = Symbol('fail');

/** A route that never answers: the screen stays in its loading state. */
export const pending = { [PENDING]: true } as const;

interface Failure { [FAIL]: { status: number; code: string; message: string } }

/** A route that answers with an API error. */
export const fail = (status: number, code: string, message: string): Failure => ({ [FAIL]: { status, code, message } });

/** The `{items}` envelope of list and page endpoints. */
export const items = <T>(rows: T[], nextCursor?: string) => ({ items: rows, ...(nextCursor ? { nextCursor } : {}) });

/** A fixture: the JSON body, a text body, `pending`, `fail(...)`, or a function of the request. */
export type Fixture = unknown;
export type Routes = Record<string, Fixture>;

/** "METHOD path" with the API base, leading slash and query removed. */
export function routeKey(method: string, url: string): string {
  const path = url.split('?')[0].replace(/^\/?(api\/v1\/)?/, '');
  return `${method.toUpperCase()} ${path}`;
}

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

function waitForAbort(signal: AbortSignal | null | undefined): Promise<Response> {
  return new Promise((_, reject) => {
    signal?.addEventListener('abort', () => reject(new DOMException('cancelled', 'AbortError')));
  });
}

function respond(fixture: Fixture, signal: AbortSignal | null | undefined): Promise<Response> | Response {
  if (fixture === pending) return waitForAbort(signal);
  if (fixture && typeof fixture === 'object' && FAIL in fixture) {
    const f = (fixture as Failure)[FAIL];
    return json(f.status, { error: { code: f.code, message: f.message } });
  }
  if (fixture === undefined) return new Response(null, { status: 204 });
  if (typeof fixture === 'string') return new Response(fixture, { status: 200, headers: { 'Content-Type': 'text/plain' } });
  return json(200, fixture);
}

/** A fetch that answers from `routes`: "METHOD path" first, then "path" for any method. */
export function fakeFetch(routes: Routes): typeof fetch {
  return async (input, init) => {
    const url = String(input);
    const key = routeKey(init?.method ?? 'GET', url);
    const path = key.slice(key.indexOf(' ') + 1);
    const name = key in routes ? key : path in routes ? path : undefined;
    if (name === undefined) return json(404, { error: { code: 'not_found', message: `No story fixture for ${key}` } });
    const found = routes[name];
    const fixture = typeof found === 'function' ? found(new URL(url, 'http://story.invalid/'), init) : found;
    return respond(fixture, init?.signal);
  };
}
