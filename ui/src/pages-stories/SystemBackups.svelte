<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<!-- Page composition (story only): System › Backups in each state the page can be in. -->
<script lang="ts" module>
  import type { BackupList } from '../app/api/types';
  import {
    backupArchives, backupList, restoreDone, restoreFailed, restorePending, runningBackup, scheduleOff,
  } from '../lib/storybook/backup-fixtures';

  export type Scenario = 'archives' | 'empty' | 'scheduleOff' | 'backingUp' | 'restorePending' | 'restoreFailed' | 'restored' | 'loading' | 'error' | 'stale';

  const lists: Record<Scenario, BackupList | undefined> = {
    archives: backupList(),
    empty: backupList({ archives: [] }),
    scheduleOff: backupList({ schedule: scheduleOff, archives: backupArchives.filter((a) => a.kind !== 'scheduled') }),
    backingUp: backupList({ command: runningBackup }),
    restorePending: backupList({ restore: restorePending, archives: backupArchives.map((a) => ({ ...a, pendingRestore: a.name === restorePending.archive })) }),
    restoreFailed: backupList({ restore: restoreFailed }),
    restored: backupList({ restore: restoreDone }),
    loading: undefined,
    error: undefined,
    stale: backupList(),
  };
</script>

<script lang="ts">
  import Shell from './Shell.svelte';
  import BackupsView, { type BackupAction } from '../app/screens/system/BackupsView.svelte';
  import { NOW, nowDate } from '../lib/storybook/fixtures';

  let { scenario = 'archives', ask }: { scenario?: Scenario; ask?: BackupAction } = $props();
  const list = $derived(lists[scenario]);
  const offline = $derived(scenario === 'stale');
</script>

<Shell path="/system/backups" connection={offline ? 'offline' : 'live'} offlineSince={offline ? new Date(NOW - 12 * 60_000).toISOString() : undefined}>
  <BackupsView {list} now={nowDate} loading={scenario === 'loading'} error={scenario === 'error' ? 'lootarr did not answer in time.' : undefined}
    errorCode={scenario === 'error' ? 'timeout' : undefined} onretry={() => {}} staleSince={offline ? new Date(NOW - 12 * 60_000).toISOString() : undefined}
    ask={ask && list?.archives[0] ? { action: ask, name: list.archives[0].name } : undefined} />
</Shell>
