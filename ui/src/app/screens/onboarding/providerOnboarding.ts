// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// The provider onboarding as a pure step model: offer → (install) → the
// provider's steps → preview → create. Every owner action moves the model
// once, so the default path can be counted (start, one Continue per step,
// Create). The screen binds this model to the API.
import type { ModuleField, ModuleSchema } from '../../../lib/forms/plugin-types';
import type { ProviderOffer, ProviderOfferInstalled } from '../../api/types';

export type Phase = 'offer' | 'install' | 'steps' | 'preview' | 'done' | 'skipped';

export interface Model {
  phase: Phase;
  /** The provider being set up. */
  provider?: string;
  /** Index into the provider's steps while phase is 'steps'. */
  step: number;
  values: Record<string, unknown>;
  /** "Use <first profile> for new series and movies" (on by default). */
  useAsDefault: boolean;
  /** Owner actions taken so far. */
  actions: number;
}

/** The model at the start: the offer, or nothing to do. */
export function start(offer: ProviderOffer | undefined, firstRun: boolean): Model {
  const visible = !!offer && (firstRun ? offer.show : offer.showOnEmpty);
  return { phase: visible ? 'offer' : 'skipped', step: 0, values: {}, useAsDefault: true, actions: 0 };
}

/** The one provider the offer leads to when there is no choice to make. */
export function soleChoice(offer: ProviderOffer): { id: string; installed: boolean } | undefined {
  if (offer.installed.length === 1) return { id: offer.installed[0].id, installed: true };
  if (!offer.installed.length && offer.catalogue.length === 1) return { id: offer.catalogue[0].id, installed: false };
  return undefined;
}

const act = (m: Model, patch: Partial<Model>): Model => ({ ...m, ...patch, actions: m.actions + 1 });

/** The owner picked a provider ("Set up"): install it first when it is from the catalogue. */
export function choose(m: Model, id: string, installed: boolean, provider?: ProviderOfferInstalled): Model {
  return act(m, { provider: id, phase: installed ? 'steps' : 'install', step: 0, values: provider ? initialValues(provider.schema) : {} });
}

/** The install finished; the steps start with the schema defaults. */
export function installed(m: Model, provider: ProviderOfferInstalled): Model {
  return { ...m, phase: 'steps', step: 0, values: initialValues(provider.schema) };
}

/** Continue: the next step, or the preview after the last one. */
export function next(m: Model, provider: ProviderOfferInstalled): Model {
  const last = provider.onboarding.steps.length - 1;
  return m.step >= last ? act(m, { phase: 'preview' }) : act(m, { step: m.step + 1 });
}

/** Back: the previous step (from the preview, the last step). */
export function back(m: Model, provider: ProviderOfferInstalled): Model {
  if (m.phase === 'preview') return act(m, { phase: 'steps', step: provider.onboarding.steps.length - 1 });
  return act(m, { step: Math.max(0, m.step - 1) });
}

export const setValues = (m: Model, values: Record<string, unknown>): Model => ({ ...m, values: { ...m.values, ...values } });
export const toggleDefault = (m: Model): Model => act(m, { useAsDefault: !m.useAsDefault });
export const created = (m: Model): Model => act(m, { phase: 'done' });
export const skip = (m: Model): Model => act(m, { phase: 'skipped' });

/** A field's default in the shape the module reads. */
function defaultOf(f: ModuleField): unknown {
  return f.default;
}

/** The schema defaults (onboarding starts from them). */
export function initialValues(schema: ModuleSchema): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const f of schema.fields) if (f.default !== undefined && f.type !== 'secret') out[f.key] = defaultOf(f);
  return out;
}

/** One step's part of the schema: its fields in step order, no groups or actions. */
export function stepSchema(provider: ProviderOfferInstalled, step: number): ModuleSchema {
  const keys = provider.onboarding.steps[step]?.fields ?? [];
  const byKey = new Map(provider.schema.fields.map((f) => [f.key, f]));
  return { fields: keys.map((k) => byKey.get(k)).filter((f): f is ModuleField => !!f) };
}

/** The wizard steps: the provider's, then the preview. */
export function wizardSteps(provider: ProviderOfferInstalled): { id: string; label: string; description?: string }[] {
  return [...provider.onboarding.steps.map((s, i) => ({ id: `s${i}`, label: s.title, description: s.description })),
    { id: 'preview', label: 'Check and create' }];
}

/** The id of the current wizard step. */
export const currentStep = (m: Model): string => (m.phase === 'preview' ? 'preview' : `s${m.step}`);
