<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Story helper: the chat bot's vocabulary as read from its marks file: every mark with its
  meaning, its emoji and its character art, what it says and where it is used, then the glyphs
  both families share.
-->
<script lang="ts">
  import { marks } from '../marks';

  const list = (types: string[]) => types.join(', ');
</script>

<div class="vocabulary">
  <table>
    <caption>Marks: one meaning, two families</caption>
    <thead>
      <tr>
        <th scope="col">Meaning</th>
        <th scope="col">Emoji</th>
        <th scope="col">Character art</th>
        <th scope="col">Description</th>
        <th scope="col">Used in</th>
      </tr>
    </thead>
    <tbody>
      {#each marks.marks as mark (mark.key)}
        <tr>
          <th scope="row"><code>{mark.key}</code>{#if mark.word}<span class="word">{mark.word}</span>{/if}</th>
          <td class="glyph">{mark.emoji}</td>
          <td class="glyph">{mark.text}</td>
          <td>{mark.description}</td>
          <td class="used">{list(mark.usedIn)}</td>
        </tr>
      {/each}
    </tbody>
  </table>

  <table>
    <caption>Glyphs both families share</caption>
    <thead>
      <tr>
        <th scope="col">Meaning</th>
        <th scope="col">Glyph</th>
        <th scope="col">Description</th>
        <th scope="col">Used in</th>
      </tr>
    </thead>
    <tbody>
      {#each marks.neutral as mark (mark.key)}
        <tr>
          <th scope="row"><code>{mark.key}</code></th>
          <td class="glyph">{mark.glyph}</td>
          <td>{mark.description}</td>
          <td class="used">{list(mark.usedIn)}</td>
        </tr>
      {/each}
    </tbody>
  </table>
</div>

<style>
  .vocabulary { display: grid; gap: var(--space-6); }
  table { width: 100%; border-collapse: collapse; font-size: var(--text-sm); }
  caption { padding-bottom: var(--space-2); text-align: start; font-size: var(--text-md); font-weight: var(--weight-semibold); color: var(--ink); }
  th, td { padding: var(--space-1-5) var(--space-2); border-bottom: var(--border-w) solid var(--line); text-align: start; vertical-align: top; }
  thead th { background: var(--surface-sunken); color: var(--ink-muted); font-weight: var(--weight-medium); }
  tbody th { font-weight: var(--weight-regular); white-space: nowrap; }
  .word { display: block; color: var(--ink-muted); font-size: var(--text-xs); }
  .glyph { font-size: var(--text-lg); line-height: 1; text-align: center; }
  .used { color: var(--ink-muted); }
</style>
