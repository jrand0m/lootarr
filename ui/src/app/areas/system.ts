// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import Health from '../screens/system/Health.svelte';
import Tasks from '../screens/system/Tasks.svelte';
import Logs from '../screens/system/Logs.svelte';
import Backups from '../screens/system/Backups.svelte';
import Federation from '../screens/system/Federation.svelte';
import Migration from '../screens/system/Migration.svelte';
import About from '../screens/system/About.svelte';
import type { AreaModule } from '../areas';

export const screens = { health: Health, tasks: Tasks, logs: Logs, backups: Backups, federation: Federation, migration: Migration, about: About } as unknown as AreaModule['screens'];
