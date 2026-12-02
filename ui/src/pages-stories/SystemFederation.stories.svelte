<script module lang="ts">
  import { defineMeta } from '@storybook/addon-svelte-csf';
  import SystemFederation from './SystemFederation.svelte';
  import { fullscreen, desktopLight, desktopDark, phoneLight, phoneDark } from './story-params';

  const { Story } = defineMeta({ title: 'Pages/System Federation', component: SystemFederation, parameters: fullscreen });
</script>

<Story name="Healthy" args={{ scenario: 'healthy' }} globals={desktopLight} />
<Story name="Healthy dark" args={{ scenario: 'healthy' }} globals={desktopDark} />
<Story name="Healthy phone" args={{ scenario: 'healthy' }} globals={phoneLight} />
<Story name="Degraded peer" args={{ scenario: 'degraded' }} globals={desktopLight} />
<Story name="Degraded peer phone dark" args={{ scenario: 'degraded' }} globals={phoneDark} />
<Story name="Mode mismatch" args={{ scenario: 'mismatch' }} globals={desktopLight} />
<Story name="Transfers" args={{ scenario: 'transfers' }} globals={desktopLight} />
<Story name="Offers" args={{ scenario: 'offers' }} globals={desktopLight} />
<Story name="Empty" args={{ scenario: 'empty' }} globals={desktopLight} />
<Story name="Off" args={{ scenario: 'off' }} globals={desktopLight} />
<Story name="Off phone dark" args={{ scenario: 'off' }} globals={phoneDark} />
