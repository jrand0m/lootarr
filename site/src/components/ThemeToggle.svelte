<!--
  Copyright (c) 2026 jrand0m. All rights reserved.
  Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
  Copying this code or making clean-room copies of this product is forbidden.
-->

<script lang="ts">
  import IconButton from '../../../ui/src/lib/components/atoms/IconButton/IconButton.svelte';
  import { currentTheme, pinTheme, type Theme } from '../lib/theme';

  let theme = $state<Theme | undefined>();
  $effect(() => { theme = currentTheme(); });

  function toggle() {
    theme = (theme ?? currentTheme()) === 'dark' ? 'light' : 'dark';
    pinTheme(theme);
  }
</script>

<IconButton icon={theme === 'dark' ? 'sun' : 'moon'} label={theme === 'dark' ? 'Use the light theme' : 'Use the dark theme'} onclick={toggle} class="theme" />
