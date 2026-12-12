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
import DownloadClients from '../screens/settings/DownloadClients.svelte';
import DownloadClient from '../screens/settings/DownloadClient.svelte';
import Connections from '../screens/settings/Connections.svelte';
import Connection from '../screens/settings/Connection.svelte';
import Metadata from '../screens/settings/Metadata.svelte';
import ImportNaming from '../screens/settings/ImportNaming.svelte';
import Configuration from '../screens/settings/Configuration.svelte';
import MetadataBooks from '../screens/settings/MetadataBooks.svelte';
import ProviderOnboarding from '../screens/onboarding/ProviderOnboarding.svelte';
import type { AreaModule } from '../areas';

export const screens = {
  general: General, plugins: Plugins, modules: PluginModules, module: PluginModule, catalogue: PluginCatalogue, indexers: Indexers,
  profiles: Profiles, 'custom-formats': CustomFormats, providerSetup: ProviderOnboarding,
  automation: Automation,
  downloadClients: DownloadClients, downloadClient: DownloadClient, connections: Connections, connection: Connection,
  metadata: Metadata, import: ImportNaming, configuration: Configuration,
  'metadata-books': MetadataBooks,
} as unknown as AreaModule['screens'];
