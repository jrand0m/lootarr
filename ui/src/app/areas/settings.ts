// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import General from '../screens/settings/General.svelte';
import Plugins from '../screens/settings/Plugins.svelte';
import PluginModules from '../screens/settings/PluginModules.svelte';
import PluginModule from '../screens/settings/PluginModule.svelte';
import PluginCatalogue from '../screens/settings/PluginCatalogue.svelte';
import Indexers from '../screens/settings/Indexers.svelte';
import Profiles from '../screens/settings/Profiles.svelte';
import CustomFormats from '../screens/settings/CustomFormats.svelte';
import Automation from '../screens/settings/Automation.svelte';
import ProviderOnboarding from '../screens/onboarding/ProviderOnboarding.svelte';
import type { AreaModule } from '../areas';

export const screens = {
  general: General, plugins: Plugins, modules: PluginModules, module: PluginModule, catalogue: PluginCatalogue, indexers: Indexers,
  profiles: Profiles, 'custom-formats': CustomFormats, providerSetup: ProviderOnboarding,
  automation: Automation,
} as unknown as AreaModule['screens'];
