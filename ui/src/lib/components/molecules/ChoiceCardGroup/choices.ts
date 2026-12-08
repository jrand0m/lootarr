// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Multi-select rules shared by ChoiceCardGroup and MultiselectField. Pure.

export interface ChoiceOption {
  value: string;
  label: string;
  description?: string;
  /** Options with the same group are shown together, in first-appearance order. */
  group?: string;
  /** Chosen on its own: selecting it clears the others, selecting another clears it. */
  exclusive?: boolean;
  disabled?: boolean;
}

/** The selection after turning one option on or off (min/max respected). */
export function toggleChoice(value: string[], options: ChoiceOption[], v: string, on: boolean, min = 0, max = 0): string[] {
  const opt = options.find((o) => o.value === v);
  if (!opt) return value;
  if (!on) {
    const next = value.filter((x) => x !== v);
    return next.length < min ? value : next;
  }
  if (opt.exclusive) return [v];
  const exclusive = new Set(options.filter((o) => o.exclusive).map((o) => o.value));
  const next = [...value.filter((x) => x !== v && !exclusive.has(x)), v];
  return max > 0 && next.length > max ? value : next;
}

/** Options split into their groups, in first-appearance order ("" for ungrouped). */
export function groupChoices(options: ChoiceOption[]): { group: string; options: ChoiceOption[] }[] {
  const out: { group: string; options: ChoiceOption[] }[] = [];
  for (const o of options) {
    const g = o.group ?? '';
    let entry = out.find((e) => e.group === g);
    if (!entry) out.push((entry = { group: g, options: [] }));
    entry.options.push(o);
  }
  return out;
}
