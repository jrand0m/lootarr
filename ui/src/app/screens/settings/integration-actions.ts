// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// The integration API calls the section screens share: save (create or
// change), test, switch on or off and delete, with the server's refusals
// turned into what the views show.
import { ApiError, type Client } from '../../api/client';
import type { IntegrationInput, IntegrationSection, IntegrationTest } from '../../api/types';
import { fieldErrors, refusedTest } from './indexers';
import type { Refusal } from './integrations';

/** A refused delete: the downloads that still use the client, or the server's message. */
export interface DeleteRefusal { downloads?: number; message?: string }

export interface SectionActions {
  /** Creates the object (no key) or changes it. */
  onsave: (section: IntegrationSection, input: IntegrationInput, key?: string) => Promise<Refusal | void>;
  ontest: (section: IntegrationSection, key: string) => Promise<IntegrationTest>;
  ondelete: (section: IntegrationSection, key: string) => Promise<DeleteRefusal | void>;
}

const path = (section: IntegrationSection, key?: string) =>
  key === undefined ? `integrations/${section}` : `integrations/${section}/${encodeURIComponent(key)}`;

/** A 422 becomes field messages or the failed test, a 409 its message; anything else is thrown. */
export function refusalOf(e: unknown): Refusal {
  if (!(e instanceof ApiError) || e.status === 0 || e.status >= 500) throw e;
  if (e.status !== 422) return { message: e.message };
  const test = refusedTest(e.body) as IntegrationTest | undefined;
  return test ? { test } : { fields: fieldErrors(e.body), message: e.message };
}

/** What sending a test notification answers. */
interface SentTest { title: string; sent: boolean; error?: string }

/** Sends a sample message through a notification and reports it as a test. */
async function sendTest(api: Client, key: string): Promise<IntegrationTest> {
  const start = Date.now();
  const p = await api.post<SentTest>(`notifications/${encodeURIComponent(key)}/test`);
  return { ok: p.sent, message: p.sent ? `sent "${p.title}"` : (p.error ?? 'not sent'), elapsedMs: Date.now() - start };
}

/** The actions over the API; a notification's test sends a real message; `after` runs once a change is saved (reload the rows). */
export function sectionActions(api: Client, after: () => void): SectionActions {
  return {
    async onsave(section, input, key) {
      try {
        if (key === undefined) await api.post(path(section), input);
        else await api.put(path(section, key), input);
      } catch (e) {
        return refusalOf(e);
      }
      after();
    },
    ontest: (section, key) => (section === 'notifications' ? sendTest(api, key) : api.post<IntegrationTest>(`${path(section, key)}/test`)),
    async ondelete(section, key) {
      try {
        await api.del(path(section, key));
      } catch (e) {
        if (e instanceof ApiError && e.code === 'in_use') return { downloads: Number(e.body.downloads ?? 0) };
        return { message: refusalOf(e).message };
      }
      after();
    },
  };
}
