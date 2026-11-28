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
