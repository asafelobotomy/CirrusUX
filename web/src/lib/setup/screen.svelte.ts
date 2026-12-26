// The wizard takes the whole window while the address is #/setup.
import Setup from '../../pages/setup/Setup.svelte';
import { setFullScreen } from '../shell/full.svelte';
import { inSetup } from './wizard.svelte';

$effect.root(() => {
  $effect(() => {
    if (!inSetup()) return;
    setFullScreen(Setup);
    return () => setFullScreen(null);
  });
});
