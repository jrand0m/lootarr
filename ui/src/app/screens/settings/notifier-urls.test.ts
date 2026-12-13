// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import { describe, expect, it } from 'vitest';
import { buildUrl, maskUrl, parseUrl, serviceSchemas } from './notifier-urls';

describe('service URLs', () => {
  it('builds the ntfy URL the notifier reads and reads it back', () => {
    const v = { host: 'ntfy.harbour:8080', topic: 'dock alerts', user: 'me', password: 'p@ss', token: '', priority: '4', http: true };
    const url = buildUrl('ntfy', v);
    expect(url).toBe('ntfy://me:p%40ss@ntfy.harbour:8080/dock%20alerts?priority=4&scheme=http');
    expect(parseUrl(url)).toEqual({ service: 'ntfy', values: v });
    expect(buildUrl('ntfy', { host: 'ntfy.sh', topic: 't', token: 'tk' })).toBe('ntfy://ntfy.sh/t?token=tk');
    expect(buildUrl('ntfy', { host: 'ntfy.sh', topic: 't', user: 'me' })).toBe('ntfy://me@ntfy.sh/t');
  });

  it('builds the Pushover URL with the token as password and the user key as host', () => {
    const v = { token: 'apptoken', user: 'userkey', devices: 'phone,tablet', priority: '1' };
    const url = buildUrl('pushover', v);
    expect(url).toBe('pushover://shoutrrr:apptoken@userkey/?devices=phone%2Ctablet&priority=1');
    expect(parseUrl(url)).toEqual({ service: 'pushover', values: v });
  });

  it('builds a signed webhook URL and keeps the receiver query apart from lootarr options', () => {
    const v = { url: 'https://hooks.harbour/in?room=7', secret: 's3', signatureHeader: 'X-Sig' };
    const url = buildUrl('webhook', v);
    expect(url).toBe('generic+https://hooks.harbour/in?room=7&secret=s3&signatureHeader=X-Sig');
    expect(parseUrl(url)).toEqual({ service: 'webhook', values: v });
    expect(buildUrl('webhook', { url: 'http://box/hook' })).toBe('generic+http://box/hook');
  });

  it('keeps any other URL raw', () => {
    expect(parseUrl('telegram://token@telegram?chats=@dock')).toEqual({ service: 'raw', url: 'telegram://token@telegram?chats=@dock' });
    expect(parseUrl('not a url')).toEqual({ service: 'raw', url: 'not a url' });
    expect(parseUrl('generic+ftp://box/x')).toMatchObject({ service: 'raw' });
    expect(parseUrl('ntfy:/topic')).toEqual({ service: 'raw', url: 'ntfy:/topic' });
    expect(parseUrl('pushover:/x')).toEqual({ service: 'raw', url: 'pushover:/x' });
    expect(parseUrl('generic+https:/x')).toEqual({ service: 'raw', url: 'generic+https:/x' });
  });

  it('reads a bare URL into empty optional fields', () => {
    expect(parseUrl('ntfy://ntfy.sh/t')).toEqual({ service: 'ntfy',
      values: { host: 'ntfy.sh', topic: 't', user: '', password: '', token: '', priority: '', http: false } });
    expect(parseUrl('pushover://shoutrrr:tk@uk/')).toEqual({ service: 'pushover', values: { token: 'tk', user: 'uk', devices: '', priority: '' } });
    expect(parseUrl('generic+http://box/hook')).toEqual({ service: 'webhook', values: { url: 'http://box/hook', secret: '', signatureHeader: '' } });
    expect(parseUrl('generic+https://box/hook?room=7')).toEqual({ service: 'webhook',
      values: { url: 'https://box/hook?room=7', secret: '', signatureHeader: '' } });
  });

  it('masks every credential in the preview', () => {
    expect(maskUrl('ntfy://me:secret@ntfy.sh/t?token=abc&priority=4')).toBe('ntfy://••••@ntfy.sh/t?token=••••&priority=4');
    expect(maskUrl('generic+https://h/x?secret=s3')).toBe('generic+https://h/x?secret=••••');
    expect(maskUrl('ntfy://ntfy.sh/t')).toBe('ntfy://ntfy.sh/t');
  });

  it('has a form per service with its credentials as secrets', () => {
    expect(serviceSchemas.ntfy.fields.filter((f) => f.secret).map((f) => f.key)).toEqual(['token', 'password']);
    expect(serviceSchemas.pushover.fields.filter((f) => f.required).map((f) => f.key)).toEqual(['token', 'user']);
  });
});
