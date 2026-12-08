<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!--
  Settings › Installed modules › one module (routed): loads the module, the policy and the config
  export (values of the instances using it), refetches on module changes, and turns actions,
  draft checks, rollback and uninstall into API calls.
-->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { ApiError } from '../../api/client';
  import type { ActionResult, FormatRow, ModuleInfo, ModuleList, ProblemList, ProfileRow, ProviderDetail, ProviderPreview } from '../../api/types';
  import ProviderPanel from './plugins/ProviderPanel.svelte';
  import type { ActionReply } from '../../../lib/components/organisms/PluginSettingsForm/PluginSettingsForm.svelte';
  import { parseEnvExport } from '../../model';
  import PluginModuleView from './PluginModuleView.svelte';
  import { changeError, instanceViews, problemsOf } from './plugin-modules';
  import type { ScreenProps } from '../../screen';

  let { params = {} }: ScreenProps = $props();
  const { api, live, status, toasts, navigate } = app();
  const id = $derived(params.id ?? '');
  const path = $derived(`plugins/modules/${encodeURIComponent(id)}`);

  const mod = new Resource((s) => api.get<ModuleInfo>(path, undefined, s));
  const policy = new Resource((s) => api.get<ModuleList>('plugins/modules', undefined, s));
  const cfg = new Resource(async () => parseEnvExport(await api.text('config/export', { format: 'env', full: true })));
  const providerPath = $derived(`profile-providers/${encodeURIComponent(id)}`);
  const provider = new Resource((s) => api.get<ProviderDetail>(providerPath, undefined, s));
  const owned = new Resource(async (s) => {
    const [p, f] = await Promise.all([api.list<ProfileRow>('qualityprofiles', undefined, s), api.list<FormatRow>('customformats', undefined, s)]);
    return [...p, ...f].filter((r) => r.origin === 'plugin' && r.plugin?.module === id).map((r) => r.name);
  });

  onMount(() => {
    void policy.load();
    void cfg.load();
    if (!status.data) void status.load();
    const offs = [
      refetchOn(live, ['plugin.changed', 'plugin.loaded'], () => { void mod.load(true); void policy.load(true); }),
      refetchOn(live, ['config.applied'], () => { void cfg.load(true); void mod.load(true); }),
      refetchOn(live, ['quality.changed', 'plugin.changed', 'config.applied'], () => { if (mod.data?.kind === 'profiles') { void provider.load(true); void owned.load(true); } }),
    ];
    return () => offs.forEach((off) => off());
  });
  $effect(() => {
    void path;
    void mod.load();
  });
  $effect(() => {
    if (mod.data?.kind === 'profiles') { void provider.load(); void owned.load(); }
  });

  /** A plan that changed since it was shown comes back as the new preview. */
  function changedPreview(e: unknown): ProviderPreview | undefined {
    return e instanceof ApiError && e.code === 'planChanged' ? (e.body as { preview?: ProviderPreview })?.preview : undefined;
  }
  const onpreview = (settings: Record<string, unknown>) => api.post<ProviderPreview>(`${providerPath}/preview`, { settings });
  async function onsave(req: object): Promise<ProviderPreview | void> {
    try {
      await api.put(providerPath, req);
      toasts.push({ tone: 'ok', message: 'Saved and applied' });
      await provider.load(true);
    } catch (e) {
      const p = changedPreview(e);
      if (p) return p;
      throw e;
    }
  }
  async function onapply(planId: string): Promise<ProviderPreview | void> {
    try {
      await api.post(`${providerPath}/apply`, { planId });
      toasts.push({ tone: 'ok', message: 'Applied' });
      await provider.load(true);
    } catch (e) {
      const p = changedPreview(e);
      if (p) return p;
      throw e;
    }
  }
  const onreattach = (keys: string[]) => api.post<ProviderPreview>(`${providerPath}/reattach`, { keys });

  const providerDetail = $derived(provider.data);
  const notFound = $derived(mod.error instanceof ApiError && mod.error.status === 404);
  const instances = $derived(mod.data ? instanceViews(mod.data, cfg.data?.instances ?? []) : []);

  async function onaction(action: string, instance: string | undefined, values: Record<string, unknown>): Promise<ActionReply> {
    try {
      return await api.post<ActionResult>(`${path}/actions/${encodeURIComponent(action)}`, { instance, values: instance ? {} : values });
    } catch (e) {
      if (e instanceof ApiError && e.status === 422) {
        const problems = problemsOf(e.body);
        if (problems.length) return { problems };
        if (e.code === 'text_refused') return { refused: true };
      }
      throw e;
    }
  }
  async function onvalidate(values: Record<string, unknown>) {
    const r = await api.post<ProblemList>(`${path}/validate`, { values });
    return r.problems ?? [];
  }
  async function onchange(change: 'rollback' | 'uninstall', m: ModuleInfo): Promise<string | void> {
    try {
      if (change === 'rollback') mod.data = await api.post<ModuleInfo>(`${path}/rollback`);
      else await api.del(path);
      toasts.push({ tone: 'ok', message: change === 'rollback' ? `Rolled back ${m.manifest.name || m.id}` : `Uninstalled ${m.manifest.name || m.id}` });
      if (change === 'uninstall') navigate('/settings/plugins/modules');
    } catch (e) {
      if (e instanceof ApiError) return changeError(e.code, e.message);
      throw e;
    }
  }
</script>

<PluginModuleView {id} module={notFound ? undefined : mod.data} {instances} policy={policy.data?.policy} source={status.data?.configSource}
  loading={mod.loading && !mod.data} error={mod.error && !notFound ? { message: mod.error.message, label: mod.error.label } : undefined}
  onretry={mod.retry} {onaction} {onvalidate} {onchange} staying={owned.data ?? []}>
  {#snippet provider()}
    {#if providerDetail}
      <ProviderPanel detail={providerDetail} {onpreview} {onsave} {onapply} {onreattach} />
    {/if}
  {/snippet}
</PluginModuleView>
