// The deployment samples still carry the project's previous name; text read from them is shown
// under the current one. Every letter case the samples use is covered.
const names: [RegExp, string][] = [
  [/corsarr/g, 'lootarr'],
  [/Corsarr/g, 'Lootarr'],
  [/CORSARR/g, 'LOOTARR'],
];

export function rename(text: string): string {
  return names.reduce((s, [from, to]) => s.replace(from, to), text);
}

/** True when text still holds the previous name in any letter case. */
export function hasOldName(text: string): boolean {
  return /corsarr/i.test(text);
}
