// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Settings › Import & naming: the pure view logic. Naming facts, the tokens
// a template uses, import facts and recycle rule modes in plain words.
import type { Property } from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
import type { TemplateToken } from '../../../lib/components/molecules/TemplateInput/TemplateInput.svelte';
import type { MediaKind, Tone } from '../../../lib/tokens';
import type { KindNaming, NamingView } from '../../api/types';

const titles: Record<MediaKind, string> = { tv: 'TV', movie: 'Movies', music: 'Music', book: 'Books' };
export const kindTitle = (k: MediaKind) => titles[k];

const colons: Record<string, string> = {
  delete: 'Removed ("A: B" becomes "A B")', dash: 'Dash ("A: B" becomes "A- B")',
  spaceDash: 'Spaced dash ("A: B" becomes "A - B")', smart: 'Smart ("A: B" becomes "A - B", "12:30" becomes "1230")',
};

/** Rename and colon handling of one kind. */
export function namingFacts(k: KindNaming): Property[] {
  return [
    { key: 'rename', label: 'Rename files', value: k.rename ? 'Yes, with the templates below' : 'No, files keep their names' },
    { key: 'colon', label: 'Colons in titles', value: colons[k.colon] ?? k.colon, managed: k.colonManagedBy },
  ];
}

/** The tokens a template uses, in order of first use: "{Series Title} ({Year})" → Series Title, Year. */
export function templateTokens(template: string): TemplateToken[] {
  const seen = new Set<string>();
  for (const m of template.matchAll(/\{([^{}:]+)(?::[^{}]+)?\}/g)) seen.add(m[1].trim());
  return [...seen].map((token) => ({ token }));
}

const ruleNames: Record<string, string> = {
  upgradereplace: 'Replaced files on upgrade', itemdelete: 'Files of deleted items', recyclepurge: 'Emptying the recycle folder',
};
const modeNames: Record<string, string> = { live: 'Acts', 'dry-run': 'Logs only', off: 'Off', '': 'Default' };

/** A recycle rule mode as its badge says it. */
export const modeText = (mode: string) => modeNames[mode] ?? mode;

/** Tone of a rule mode badge: acting rules are ok, logging ones informative, off ones neutral. */
export function ruleTone(text: string): Tone {
  if (text === modeNames.live) return 'ok';
  if (text === modeNames['dry-run']) return 'info';
  return 'neutral';
}

/** How imports place files, then each recycle rule with its mode. */
export function importFacts(i: NamingView['import']): Property[] {
  return [
    { key: 'placement', label: 'Placing files', value: i.placement === 'hardlink, else copy' ? 'Hard link, else copy' : i.placement },
    { key: 'samples', label: 'Sample files', value: i.samples === 'skipped' ? 'Left out' : i.samples },
    { key: 'extras', label: 'Extra files kept', value: i.extras.length ? i.extras.join(', ') : 'None' },
    { key: 'recycleDays', label: 'Recycle folder keeps', value: `${i.recycleDays} days` },
    ...Object.keys(ruleNames).map((id) => ({ key: id, label: ruleNames[id], value: modeText(i.recycleRules[id] ?? ''), custom: true })),
  ];
}
