// One component can take the whole screen, in place of the menu and the page:
// the setup wizard does. Dialogs and toasts still work on top of it.
import type { Component } from 'svelte';

let page = $state.raw<Component | null>(null);
/** What takes the whole screen now. Null is the panel as usual. */
export const fullScreen = (): Component | null => page;
export const setFullScreen = (c: Component | null): void => void (page = c);
