// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import Queue from '../screens/activity/Queue.svelte';
import History from '../screens/activity/History.svelte';
import Blocklist from '../screens/activity/Blocklist.svelte';
// Torrents loads as its own chunk on first visit, so the queue and history stay light.
import Torrents from '../screens/activity/TorrentsLazy.svelte';
import Automation from '../screens/activity/Automation.svelte';
import AutomationRun from '../screens/activity/AutomationRun.svelte';
import type { AreaModule } from '../areas';

export const screens = { queue: Queue, history: History, blocklist: Blocklist, torrents: Torrents, automation: Automation, automationRun: AutomationRun } as unknown as AreaModule['screens'];
