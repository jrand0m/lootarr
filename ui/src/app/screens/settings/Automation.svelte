<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Settings › Automation: the rules' modes (going live asks first) and the effective automation settings. Rule events keep it current. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { app } from '../../context.svelte';
  import { Resource } from '../../resource.svelte';
  import { refetchOn } from '../../live.svelte';
  import { RULE_EVENTS, loadLeaves } from '../../automation';
  import { RuleControls } from '../../rulecontrols.svelte';
  import RuleConfirm from '../activity/RuleConfirm.svelte';
  import ManagedBanner from './ManagedBanner.svelte';
  import AutomationView from './AutomationView.svelte';

  const { api, live, toasts, status } = app();
  const controls = new RuleControls(api, toasts);
  const rules = controls.rules;
  const leaves = new Resource((s) => loadLeaves(api, s));
  onMount(() => {
    void rules.load();
    void leaves.load();
    if (!status.data) void status.load();
    return refetchOn(live, RULE_EVENTS, () => void rules.load(true), 400);
  });
  const src = $derived(status.data?.configSource);
</script>

<AutomationView rules={controls.rows} rulesLoading={rules.loading && !rules.data} rulesError={rules.error?.message} onrulesretry={rules.retry}
  busy={controls.busy} onmodechange={controls.change} onmodereset={controls.reset}
  leaves={leaves.data?.items} leavesLoading={leaves.loading} leavesError={leaves.error?.message} onleavesretry={leaves.retry}>
  {#snippet banner()}<ManagedBanner kind={src?.kind} path={src?.path} />{/snippet}
</AutomationView>

<RuleConfirm {controls} />
