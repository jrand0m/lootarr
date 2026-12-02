import Health from '../screens/system/Health.svelte';
import Tasks from '../screens/system/Tasks.svelte';
import Federation from '../screens/system/Federation.svelte';
import Migration from '../screens/system/Migration.svelte';
import About from '../screens/system/About.svelte';
import type { AreaModule } from '../areas';

export const screens = { health: Health, tasks: Tasks, federation: Federation, migration: Migration, about: About } as unknown as AreaModule['screens'];
