<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Settings › Import & naming (routed): loads the naming view, refreshes on config and media kind changes. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import type { NamingView } from '../../api/types';
  import ImportNamingView from './ImportNamingView.svelte';

  const { api, live } = app();
  const view = new Resource((s) => api.get<NamingView>('naming/examples', undefined, s));

  onMount(() => {
    void view.load();
    return refetchOn(live, ['config.applied', 'mediakind.mode_changed', 'integration.changed'], () => void view.load(true));
  });
</script>

<ImportNamingView view={view.data} loading={view.loading && !view.data}
  error={view.error ? { message: view.error.message, label: view.error.label } : undefined} onretry={() => void view.load()} />
