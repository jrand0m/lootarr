// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import Dashboard from '../screens/dashboard/Dashboard.svelte';
import type { AreaModule } from '../areas';

export const screens = { dashboard: Dashboard } as unknown as AreaModule['screens'];
