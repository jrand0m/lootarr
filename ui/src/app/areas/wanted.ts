// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

import Missing from '../screens/wanted/Missing.svelte';
import MissingEpisodes from '../screens/wanted/MissingEpisodes.svelte';
import MissingAlbums from '../screens/wanted/MissingAlbums.svelte';
import Calendar from '../screens/wanted/Calendar.svelte';
import type { AreaModule } from '../areas';

export const screens = {
  missing: Missing, missingTv: MissingEpisodes, missingMusic: MissingAlbums,
  cutoff: Missing, cutoffTv: MissingEpisodes, cutoffMusic: MissingAlbums, calendar: Calendar,
} as unknown as AreaModule['screens'];
