// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Service URLs of the built-in notifier from typed forms and back: ntfy,
// Pushover and webhooks each have a form; any other URL stays raw. The
// preview masks every credential the URL carries.
import type { FormValues, SettingsSchema } from '../../../lib/forms/schema';

export type Service = 'ntfy' | 'pushover' | 'webhook';

export const services: { id: Service | 'raw'; label: string }[] = [
  { id: 'ntfy', label: 'ntfy' }, { id: 'pushover', label: 'Pushover' }, { id: 'webhook', label: 'Webhook' }, { id: 'raw', label: 'Raw URL' },
];

const priority = { key: 'priority', type: 'select' as const, label: 'Priority', options: ['1', '2', '3', '4', '5'].map((v) => ({ value: v, label: v })),
  help: 'Used when the event itself sets none.' };

export const serviceSchemas: Record<Service, SettingsSchema> = {
  ntfy: { fields: [
    { key: 'host', type: 'text', label: 'Server', required: true, mono: true, help: 'ntfy.sh or your own server, with :port when needed.' },
    { key: 'topic', type: 'text', label: 'Topic', required: true, mono: true },
    { key: 'token', type: 'text', label: 'Access token', secret: true, help: 'For a protected topic.' },
    { key: 'user', type: 'text', label: 'User name' },
    { key: 'password', type: 'text', label: 'Password', secret: true },
    { ...priority },
    { key: 'http', type: 'bool', label: 'Plain HTTP', help: 'For a server on your own network without TLS.' },
  ] },
  pushover: { fields: [
    { key: 'token', type: 'text', label: 'Application token', required: true, secret: true },
    { key: 'user', type: 'text', label: 'User key', required: true, mono: true },
    { key: 'devices', type: 'text', label: 'Devices', help: 'Comma-separated; leave empty for all of them.' },
    { ...priority, options: ['-2', '-1', '0', '1', '2'].map((v) => ({ value: v, label: v })) },
  ] },
  webhook: { fields: [
    { key: 'url', type: 'url', label: 'Address', required: true, mono: true, help: 'lootarr posts a JSON message here.' },
    { key: 'secret', type: 'text', label: 'Signing key', secret: true, help: 'Signs each message so the receiver can check it came from lootarr.' },
    { key: 'signatureHeader', type: 'text', label: 'Signature header', placeholder: 'X-Lootarr-Signature' },
  ] },
};

const str = (v: unknown) => (v === undefined || v === null ? '' : String(v).trim());

function query(pairs: [string, unknown][]): string {
  const q = new URLSearchParams();
  for (const [k, v] of pairs) if (str(v)) q.set(k, str(v));
  const text = q.toString();
  return text ? `?${text}` : '';
}

function userinfo(user: string, pass: string): string {
  if (!user && !pass) return '';
  return `${encodeURIComponent(user)}${pass ? `:${encodeURIComponent(pass)}` : ''}@`;
}

/** The service URL a typed form describes. */
export function buildUrl(service: Service, v: FormValues): string {
  switch (service) {
    case 'ntfy':
      return `ntfy://${userinfo(str(v.user), str(v.password))}${str(v.host)}/${encodeURIComponent(str(v.topic))}` +
        query([['priority', v.priority], ['token', v.token], ['scheme', v.http ? 'http' : '']]);
    case 'pushover':
      return `pushover://shoutrrr:${encodeURIComponent(str(v.token))}@${str(v.user)}/` + query([['devices', v.devices], ['priority', v.priority]]);
    case 'webhook': {
      const [proto, rest = ''] = str(v.url).split('://', 2);
      const opts = query([['secret', v.secret], ['signatureHeader', v.signatureHeader]]);
      return `generic+${proto}://${rest}${rest.includes('?') ? opts.replace('?', '&') : opts}`;
    }
  }
}

const dec = decodeURIComponent;
const param = (q: URLSearchParams, key: string) => q.get(key) ?? '';

function ntfyValues(u: URL): FormValues {
  const q = u.searchParams;
  return { host: u.host, topic: dec(u.pathname.replace(/^\//, '')), user: dec(u.username), password: dec(u.password),
    token: param(q, 'token'), priority: param(q, 'priority'), http: q.get('scheme') === 'http' };
}

function pushoverValues(u: URL): FormValues {
  return { token: dec(u.password), user: u.host, devices: param(u.searchParams, 'devices'), priority: param(u.searchParams, 'priority') };
}

// The receiver's own query stays on its address; lootarr's options come out.
function webhookValues(u: URL): FormValues {
  const q = new URLSearchParams(u.search);
  const secret = param(q, 'secret');
  const signatureHeader = param(q, 'signatureHeader');
  q.delete('secret');
  q.delete('signatureHeader');
  const rest = q.toString();
  const proto = u.protocol.slice('generic+'.length, -1);
  return { url: `${proto}://${u.host}${u.pathname}${rest ? `?${rest}` : ''}`, secret, signatureHeader };
}

const readers: Record<string, [Service, (u: URL) => FormValues]> = {
  'ntfy:': ['ntfy', ntfyValues],
  'pushover:': ['pushover', pushoverValues],
  'generic+http:': ['webhook', webhookValues],
  'generic+https:': ['webhook', webhookValues],
};

function toUrl(url: string): URL | undefined {
  try {
    return new URL(url);
  } catch {
    return undefined;
  }
}

/** A URL read back into the form it came from; other URLs stay raw. */
export function parseUrl(url: string): { service: Service; values: FormValues } | { service: 'raw'; url: string } {
  const u = toUrl(url);
  const reader = u?.host ? readers[u.protocol] : undefined;
  return u && reader ? { service: reader[0], values: reader[1](u) } : { service: 'raw', url };
}

/** The URL with every credential replaced by dots: user info, tokens and signing keys. */
export function maskUrl(url: string): string {
  return url
    .replace(/^([a-z][a-z0-9+.-]*:\/\/)([^@/?#]+)@/i, (_, scheme: string) => `${scheme}••••@`)
    .replace(/([?&](?:token|secret|apikey|key)=)[^&#]*/gi, '$1••••');
}
