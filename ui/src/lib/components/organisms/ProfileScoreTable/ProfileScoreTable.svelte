<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  ProfileScoreTable: how one release title scores in each quality profile: the matched formats
  with their signed scores, the total, whether the quality is in the profile, whether it meets
  the cutoff, and whether a format rejects it or the total stays under the minimum.

    <ProfileScoreTable scores={profileScores(reading, profiles)} />
-->
<script lang="ts" module>
  export interface ProfileScore {
    key: string;
    profile: string;
    formats: { name: string; score: number }[];
    total: number;
    rejected: boolean;
    belowMinimum: boolean;
    allowed: boolean;
    meetsCutoff: boolean;
  }

  const signed = (n: number) => (n > 0 ? `+${n}` : n < 0 ? `−${-n}` : '0');
  /** The verdict of a profile: rejected by a format first, then under the minimum, else accepted. */
  export function verdict(s: ProfileScore): { label: string; tone: 'ok' | 'warn' | 'error' } {
    if (s.rejected) return { label: 'Rejected by a format', tone: 'error' };
    if (s.belowMinimum) return { label: 'Below the minimum score', tone: 'warn' };
    if (!s.allowed) return { label: 'Quality not wanted', tone: 'warn' };
    return { label: 'Accepted', tone: 'ok' };
  }
</script>

<script lang="ts">
  import DataTable, { type Column } from '../DataTable/DataTable.svelte';
  import StatusBadge from '../../atoms/StatusBadge/StatusBadge.svelte';
  import EmptyState from '../../molecules/EmptyState/EmptyState.svelte';

  interface Props {
    scores: ProfileScore[];
    /** Accessible name: "Profile scores for …". */
    label?: string;
  }
  let { scores, label = 'Profile scores' }: Props = $props();

  const columns: Column<ProfileScore>[] = [
    { id: 'profile', label: 'Profile', value: (s) => s.profile, phone: 'title' },
    { id: 'formats', label: 'Matched formats', value: (s) => s.formats.map((f) => `${f.name} ${signed(f.score)}`).join(' · ') },
    { id: 'total', label: 'Total', width: '5rem', align: 'end', value: (s) => signed(s.total), phone: 'trailing' },
    { id: 'allowed', label: 'Quality', width: '8rem' },
    { id: 'cutoff', label: 'Cutoff', width: '9rem' },
    { id: 'verdict', label: 'Verdict', width: '13rem' },
  ];
  const height = $derived(`${Math.min(Math.max(scores.length, 1), 8) * 2.75 + 3}rem`);
</script>

<DataTable rows={scores} {columns} rowKey={(s) => s.key} {label} noun="profile" mode="table" {height}>
  {#snippet cell(s, c)}
    {#if c.id === 'formats'}{s.formats.length ? c.value?.(s) : 'No formats'}
    {:else if c.id === 'allowed'}
      {#if s.allowed}<StatusBadge label="Allowed" icon="check" tone="ok" size="sm" appearance="plain" />
      {:else}<StatusBadge label="Not in profile" icon="minus-circle" tone="warn" size="sm" appearance="plain" />{/if}
    {:else if c.id === 'cutoff'}
      {#if s.meetsCutoff}<StatusBadge label="Meets cutoff" icon="target" tone="ok" size="sm" appearance="plain" />
      {:else}<StatusBadge label="Below cutoff" icon="arrow-up" tone="info" size="sm" appearance="plain" />{/if}
    {:else if c.id === 'verdict'}
      {@const v = verdict(s)}
      <StatusBadge label={v.label} icon={v.tone === 'ok' ? 'check-circle' : v.tone === 'error' ? 'x-circle' : 'alert-triangle'} tone={v.tone} size="sm" />
    {:else}{c.value?.(s)}{/if}
  {/snippet}
  {#snippet empty()}<EmptyState title="No profiles to score against" icon="sliders" size="sm" level={4}>Add a quality profile to see how this title scores.</EmptyState>{/snippet}
</DataTable>
