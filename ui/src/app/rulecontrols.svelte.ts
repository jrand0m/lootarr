// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// The rule list as both automation screens use it: the rules from the server, a mode change
// (going live asks first), back to the default, and Run now. Every outcome ends in a toast with
// the server's own words when it refuses.
import type { Client } from './api/client';
import { toApiError } from './api/client';
import { Resource } from './resource.svelte';
import type { ToastInput } from '../lib/toast/toasts.svelte';
import type { RuleRow } from '../lib/components/organisms/RuleTable/RuleTable.svelte';
import type { RuleMode } from '../lib/components/molecules/RuleModeControl/RuleModeControl.svelte';
import { lookupStatus } from '../lib/status/vocabulary';
import { liveConfirm, loadRules, toRuleRow, type Rule } from './automation';

const modeLabel = (m: string) => lookupStatus('ruleMode', m)?.label || m;

export class RuleControls {
  readonly rules: Resource<{ items: Rule[]; acted24h: number }>;
  /** Ids of the rules whose mode change is saving. */
  busy = $state<string[]>([]);
  /** The rule waiting for the switch-to-live confirmation. */
  confirming = $state<Rule | undefined>();
  readonly #api: Client;
  readonly #toasts: { push: (t: ToastInput) => unknown };

  constructor(api: Client, toasts: { push: (t: ToastInput) => unknown }) {
    this.#api = api;
    this.#toasts = toasts;
    this.rules = new Resource((s) => loadRules(api, s));
  }

  get list(): Rule[] {
    return this.rules.data?.items || [];
  }

  get rows(): RuleRow[] {
    return this.list.map(toRuleRow);
  }

  get confirmCopy() {
    return this.confirming ? liveConfirm(this.confirming) : undefined;
  }

  ruleOf = (id: string): Rule | undefined => this.list.find((r) => r.id === id);

  /** A mode picked in the table: live waits for the confirmation, the others save at once. */
  change = (row: RuleRow, mode: RuleMode): Promise<void> | void => {
    const r = this.ruleOf(row.id);
    if (mode === 'live' && r) this.confirming = r;
    else return this.#setMode(row.id, mode);
  };

  confirm = (): Promise<void> | void => {
    const r = this.confirming;
    this.confirming = undefined;
    if (r) return this.#setMode(r.id, 'live');
  };

  cancel = (): void => {
    this.confirming = undefined;
  };

  reset = (row: RuleRow): Promise<void> =>
    this.#save(row.id, () => this.#api.del<Rule>(`rules/${row.id}/mode`), (r) => `${r.description}: back to ${modeLabel(r.mode)}`);

  runNow = async (row: RuleRow): Promise<void> => {
    try {
      await this.#api.post(`rules/${row.id}/run`);
      this.#toasts.push({ message: 'Running now', detail: row.description, tone: 'info' });
    } catch (err) {
      this.#toasts.push({ message: 'The rule did not run', detail: toApiError(err).message, tone: 'error' });
    }
  };

  #setMode(id: string, mode: RuleMode): Promise<void> {
    return this.#save(id, () => this.#api.put<Rule>(`rules/${id}/mode`, { mode }), (r) => `${r.description}: ${modeLabel(r.mode)}`);
  }

  async #save(id: string, send: () => Promise<Rule>, done: (r: Rule) => string): Promise<void> {
    this.busy = [...this.busy, id];
    try {
      const r = await send();
      const data = this.rules.data;
      if (data) this.rules.data = { ...data, items: data.items.map((x) => (x.id === r.id ? r : x)) };
      this.#toasts.push({ message: done(r), tone: 'ok' });
    } catch (err) {
      this.#toasts.push({ message: 'The mode did not change', detail: toApiError(err).message, tone: 'error' });
    } finally {
      this.busy = this.busy.filter((x) => x !== id);
    }
  }
}
