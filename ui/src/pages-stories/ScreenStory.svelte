<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Story helper for Pages/*: mounts a shipped screen inside the AppShell with the app context the
  app gives it (API client, live events, toasts, movie index, profiles, status). The API answers
  from `routes` (see fake-api.ts), so each story picks the screen's state through its fixtures.
  Not a design-system component.
-->
<script lang="ts">
  import type { Component } from 'svelte';
  import Shell from './Shell.svelte';
  import { Client } from '../app/api/client';
  import type { QualityProfile, SystemStatus } from '../app/api/types';
  import { LiveEvents } from '../app/live.svelte';
  import { MovieIndex, setApp } from '../app/context.svelte';
  import { Resource } from '../app/resource.svelte';
  import { ToastQueue } from '../lib/toast/toasts.svelte';
  import { fakeFetch, type Routes } from '../lib/storybook/fake-api';

  interface Props {
    /** The shipped screen (any props: the router passes them untyped too). */
    screen: Component<never>;
    /** Props the router would pass (params, screen id). */
    props?: Record<string, unknown>;
    /** Route path, for the shell's active navigation entry. */
    path: string;
    routes: Routes;
  }
  let { screen, props = {}, path, routes }: Props = $props();
  const Screen = $derived(screen as unknown as Component<Record<string, unknown>>);

  // svelte-ignore state_referenced_locally
  const api = new Client({ fetch: fakeFetch(routes) });
  const toasts = new ToastQueue();
  const movies = new MovieIndex(api);
  const profiles = new Resource((s) => api.list<QualityProfile>('qualityprofiles', undefined, s));
  const status = new Resource((s) => api.get<SystemStatus>('system/status', undefined, s));
  void profiles.load();
  void status.load();
  setApp({ api, live: new LiveEvents('events'), toasts, movies, profiles, status, navigate: () => {} });
</script>

<Shell {path} {toasts}>
  <Screen {...props} />
</Shell>
