<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Settings › Book metadata (routed): loads the metadata profiles and the provider's health, turns the view's actions into API calls. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { toApiError } from '../../api/client';
  import type { BookMetadataProfile, BookMetadataProfileView, IntegrationHealth } from '../../api/types';
  import MetadataBooksView, { type ProviderState } from './MetadataBooksView.svelte';

  const { api, live, toasts } = app();
  const rows = new Resource((s) => api.list<BookMetadataProfileView>('books/metadata-profiles', undefined, s));
  const health = new Resource((s) => api.list<IntegrationHealth>('health/integrations', undefined, s));
  onMount(() => {
    void rows.load();
    void health.load();
    return refetchOn(live, ['health.changed', 'config.applied'], () => { void rows.load(true); void health.load(true); });
  });

  const provider = $derived.by<ProviderState | undefined>(() => {
    const h = (health.data ?? []).find((x) => x.ref.key.toLowerCase().includes('openlibrary'));
    return h ? { name: 'Open Library', status: h.status, detail: h.lastErrorMessage, href: `#/settings/plugins/${encodeURIComponent(h.ref.key)}` } : undefined;
  });

  async function onsave(p: BookMetadataProfile, isNew: boolean): Promise<Record<string, string> | void> {
    try {
      if (isNew) await api.post('books/metadata-profiles', p);
      else await api.put(`books/metadata-profiles/${encodeURIComponent(p.key)}`, p);
      toasts.push({ message: `Saved ${p.name}`, tone: 'ok' });
      void rows.load(true);
    } catch (e) {
      const x = toApiError(e);
      return { [x.field || 'name']: x.message };
    }
  }

  async function ondelete(key: string) {
    try {
      await api.del(`books/metadata-profiles/${encodeURIComponent(key)}`);
      void rows.load(true);
    } catch (e) {
      toasts.push({ message: 'The profile was not deleted', detail: toApiError(e).message, tone: 'error' });
    }
  }
</script>

<MetadataBooksView rows={rows.data ?? []} {provider} disabled={rows.error?.code === 'kind_mode'} loading={rows.loading}
  error={rows.error?.code === 'kind_mode' ? undefined : rows.error} onretry={() => void rows.load()} {onsave} {ondelete} />
