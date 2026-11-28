<!--
  Provider onboarding (routed, settings area chunk): "Set up quality for the devices you watch on".
  Offers the installed profile provider (or installs one from the catalogue after the permission
  dialog), walks through the provider's own steps built from its settings, previews what will be
  created in plain words with the details behind "Show what this allows", and creates it. Reached
  after the first-run password (?from=setup) and from the empty Profiles page.
-->
<script lang="ts">
  import { onMount, untrack } from 'svelte';
  import WizardPage from '../../../lib/components/templates/WizardPage/WizardPage.svelte';
  import SettingsPage from '../../../lib/components/templates/SettingsPage/SettingsPage.svelte';
  import PluginSettingsForm from '../../../lib/components/organisms/PluginSettingsForm/PluginSettingsForm.svelte';
  import PluginInstallDialog from '../../../lib/components/organisms/PluginInstallDialog/PluginInstallDialog.svelte';
  import Drawer from '../../../lib/components/organisms/Drawer/Drawer.svelte';
  import Banner from '../../../lib/components/molecules/Banner/Banner.svelte';
  import EmptyState from '../../../lib/components/molecules/EmptyState/EmptyState.svelte';
  import PropertyList, { type Property } from '../../../lib/components/molecules/PropertyList/PropertyList.svelte';
  import Button from '../../../lib/components/atoms/Button/Button.svelte';
  import Checkbox from '../../../lib/components/atoms/Checkbox/Checkbox.svelte';
  import Spinner from '../../../lib/components/atoms/Spinner/Spinner.svelte';
  import { app } from '../../context.svelte';
  import { ApiError } from '../../api/client';
  import { currentRoute } from '../../../lib/route/hash';
  import { settingsSections } from '../settings/sections';
  import type { ProviderOffer, ProviderOfferInstalled, ProviderPreview } from '../../api/types';
  import { back, choose, created, currentStep, installed, next, setValues, skip, soleChoice, start, stepSchema, toggleDefault, wizardSteps, type Model } from './providerOnboarding';

  const { api, navigate, toasts } = app();
  const firstRun = currentRoute().params.get('from') === 'setup';

  let offer = $state<ProviderOffer>();
  let model = $state<Model>(start(undefined, false));
  let loadError = $state<string>();
  let preview = $state<ProviderPreview>();
  let previewError = $state<string>();
  let changed = $state(false);
  let busy = $state(false);
  let explain = $state(false);
  let installing = $state<{ id: string; name: string; version: string; permissions: ProviderOffer['catalogue'][number]['permissions'] }>();
  let installError = $state<string>();

  const provider = $derived(offer?.installed.find((p) => p.id === model.provider));
  const firstProfile = $derived(preview?.plan.entries.find((e) => e.type === 'profile' && e.action === 'create'));

  onMount(async () => {
    try {
      offer = await api.get<ProviderOffer>('onboarding/providers');
      model = start(offer, firstRun);
      const sole = soleChoice(offer);
      // Coming from the first-run screen the owner already chose "Set up": go straight in.
      if (firstRun && sole?.installed) model = { ...choose(model, sole.id, true, offer.installed[0]), actions: model.actions };
    } catch (e) {
      loadError = e instanceof Error ? e.message : String(e);
    }
  });

  function pick(id: string, isInstalled: boolean) {
    if (!offer) return;
    if (isInstalled) {
      model = choose(model, id, true, offer.installed.find((p) => p.id === id));
      return;
    }
    const c = offer.catalogue.find((x) => x.id === id);
    if (c) installing = { id, name: c.name, version: c.version, permissions: c.permissions };
    model = choose(model, id, false);
  }

  async function install() {
    if (!installing) return;
    busy = true;
    installError = undefined;
    try {
      await api.post('plugins/modules', { id: installing.id, version: installing.version });
      offer = await api.get<ProviderOffer>('onboarding/providers');
      const p = offer.installed.find((x) => x.id === installing?.id);
      if (!p) throw new Error('The plugin installed but offers no setup steps.');
      model = installed(model, p);
      installing = undefined;
    } catch (e) {
      installError = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  async function leave() {
    if (firstRun) await api.post('onboarding/providers/dismiss').catch(() => {});
    model = skip(model);
    navigate(firstRun ? '/' : '/settings/profiles');
  }

  async function loadPreview(p: ProviderOfferInstalled) {
    preview = undefined;
    previewError = undefined;
    try {
      preview = await api.post<ProviderPreview>(`profile-providers/${encodeURIComponent(p.id)}/preview`, { settings: model.values });
    } catch (e) {
      previewError = e instanceof Error ? e.message : String(e);
    }
  }

  function onstep(id: string) {
    if (!provider) return;
    const target = id === 'preview' ? provider.onboarding.steps.length : Number(id.slice(1));
    const from = model.phase === 'preview' ? provider.onboarding.steps.length : model.step;
    model = target > from ? next(model, provider) : back(model, provider);
    if (model.phase === 'preview') void loadPreview(provider);
  }

  async function create() {
    if (!provider || !preview) return;
    busy = true;
    try {
      await api.put(`profile-providers/${encodeURIComponent(provider.id)}`, { settings: model.values, applyUpdates: 'ask', planId: preview.planId });
      if (model.useAsDefault && firstProfile) {
        await api.put('preferences/default-profile', { tv: firstProfile.key, movie: firstProfile.key }).catch(() => {});
      }
      await api.post('onboarding/providers/dismiss').catch(() => {});
      model = created(model);
      toasts.push({ tone: 'ok', message: `Created ${preview.plan.entries.filter((e) => e.type === 'profile' && e.action === 'create').length} profiles` });
      navigate('/settings/profiles');
    } catch (e) {
      if (e instanceof ApiError && e.code === 'planChanged') {
        preview = (e.body as { preview?: ProviderPreview })?.preview ?? preview;
        changed = true;
      } else previewError = e instanceof Error ? e.message : String(e);
    } finally {
      busy = false;
    }
  }

  const createdNames = (p: ProviderPreview) => p.plan.entries.filter((e) => e.action === 'create');
  const rows = (p: ProviderPreview): Property[] => [
    ...p.summary.map((s, i) => ({ key: `s${i}`, label: i === 0 ? 'Summary' : '', value: s })),
    { key: 'profiles', label: 'Profiles', value: createdNames(p).filter((e) => e.type === 'profile').map((e) => e.name).join(', ') || null },
    { key: 'rules', label: 'Rules', value: String(createdNames(p).filter((e) => e.type === 'format').length) },
  ];
</script>

{#if loadError}
  <SettingsPage sections={settingsSections()} current="profiles" title="Set up quality">
    <Banner tone="error" icon="alert-octagon" title="The setup could not load">{loadError}</Banner>
  </SettingsPage>
{:else if !offer}
  <SettingsPage sections={settingsSections()} current="profiles" title="Set up quality"><Spinner label="Loading" /></SettingsPage>
{:else if model.phase === 'skipped'}
  <SettingsPage sections={settingsSections()} current="profiles" title="Set up quality">
    <EmptyState icon="sliders" title="Nothing to set up">
      No profile provider is installed, and installing one from the web UI is turned off.
      {#snippet actions()}<Button onclick={() => navigate('/settings/profiles')}>Back to profiles</Button>{/snippet}
    </EmptyState>
  </SettingsPage>
{:else if model.phase === 'offer' || model.phase === 'install'}
  <SettingsPage sections={settingsSections()} current="profiles" title="Set up quality for the devices you watch on?" description="Pick your devices and how big files should be; corsarr creates profiles that only grab files they play directly.">
    <div class="offer">
      {#each offer.installed as p (p.id)}
        <div class="choice">
          <p class="name">{p.name}</p>
          <p class="desc">{p.onboarding.description ?? p.onboarding.title}</p>
          <Button variant="primary" onclick={() => pick(p.id, true)}>Set up</Button>
        </div>
      {/each}
      {#each offer.catalogue as c (c.id)}
        <div class="choice">
          <p class="name">{c.name}</p>
          {#if c.description}<p class="desc">{c.description}</p>{/if}
          <p class="desc">Installs the plugin {c.name} {c.version} from the catalogue{c.permissions.http.hosts?.length || c.permissions.secrets?.length ? '' : ': no network access, no secrets'}.</p>
          <Button variant="primary" onclick={() => pick(c.id, false)}>Install and set up</Button>
        </div>
      {/each}
      <div><Button variant="ghost" onclick={() => void leave()}>Skip</Button></div>
    </div>
  </SettingsPage>
  {#if installing}
    <PluginInstallDialog open change="install" name={installing.name} version={installing.version} permissions={installing.permissions}
      {busy} error={installError} onconfirm={() => void install()} oncancel={() => { installing = undefined; model = { ...model, phase: 'offer' }; }} />
  {/if}
{:else if provider}
  <WizardPage title={provider.onboarding.title} description={provider.onboarding.description}
    back={{ href: '#/settings/profiles', label: 'Profiles' }} steps={wizardSteps(provider)} current={currentStep(model)}
    {busy} finishLabel="Create" {onstep} onfinish={() => void create()} oncancel={() => void leave()}>
    {#snippet children(step)}
      {#if step.id === 'preview'}
        {#if changed}<Banner tone="warn" icon="refresh" title="The plan changed">The plugin's answer changed since the preview. Check it again, then create.</Banner>{/if}
        {#if previewError}<Banner tone="error" icon="alert-octagon" title="The preview failed">{previewError}</Banner>{/if}
        {#if !preview && !previewError}<Spinner label="Working out what to create" />{/if}
        {#if preview}
          <PropertyList items={rows(preview)} />
          {#each preview.warnings as w, i (i)}<Banner tone="warn" icon="alert-triangle" title={w.text} />{/each}
          <div class="row">
            <Button variant="ghost" icon="info" onclick={() => (explain = true)}>Show what this allows</Button>
          </div>
          {#if firstProfile}
            <Checkbox label="Use {firstProfile.name} for new series and movies" checked={model.useAsDefault} onchange={() => (model = toggleDefault(model))} />
          {/if}
        {/if}
      {:else}
        {@const s = stepSchema(provider, Number(step.id.slice(1)))}
        {#key step.id}
          <PluginSettingsForm schema={s} values={untrack(() => model.values)} label={step.label} cards onvalues={(v) => (model = setValues(model, v))} />
        {/key}
      {/if}
    {/snippet}
  </WizardPage>
  <Drawer open={explain} title="What this allows" subtitle={preview?.dataVersion ? `Device data ${preview.dataVersion}` : undefined} onclose={() => (explain = false)}>
    {#each preview?.explain ?? [] as sec, i (i)}
      <section class="sec">
        <h3>{sec.title}</h3>
        <ul>{#each sec.lines as line, j (j)}<li>{line}</li>{/each}</ul>
      </section>
    {/each}
  </Drawer>
{/if}

<style>
  .offer { display: grid; gap: var(--space-4); max-width: 40rem; }
  .choice { display: grid; gap: var(--space-2); padding: var(--space-4); border: 1px solid var(--line); border-radius: var(--radius-md); }
  .choice :global(button) { justify-self: start; }
  .name { margin: 0; font-weight: var(--weight-medium); }
  .desc { margin: 0; color: var(--ink-muted); }
  .row { display: flex; gap: var(--space-2); margin-block: var(--space-3); }
  .sec h3 { font-size: var(--text-md); margin: 0 0 var(--space-1-5); }
  .sec ul { margin: 0 0 var(--space-4); padding-left: var(--space-4); }
</style>
