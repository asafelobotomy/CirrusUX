import { mount } from 'svelte';
import '@fontsource-variable/inter';
import '@fontsource-variable/jetbrains-mono';
import './lib/styles/base.css';
import './lib/styles/kit.css';
import App from './App.svelte';
import { detectGateway } from './lib/api.svelte';
import { startLive } from './lib/sync.svelte';
import { startDemoStore } from './lib/state/store.svelte';
import { loadSetup } from './lib/setup/wizard.svelte';
import './lib/setup/screen.svelte';

// With a gateway the panel shows the server's real state; on a static host
// it runs the design prototype on sample data. A gateway that can't answer
// gets a plain message instead: sample data there would look like the server.
const found = await detectGateway();
if (found === 'live') await startLive();
else if (found === 'demo') startDemoStore();
if (typeof found === 'string') await loadSetup();

// Installable app with an offline shell (PLAN §4.6). Production builds only:
// in development the worker's caching would hide changes.
if (import.meta.env.PROD && 'serviceWorker' in navigator) {
  navigator.serviceWorker.register(`/sw.js?v=${encodeURIComponent(__CIRRUSUX_VERSION__)}`).catch(() => {
    /* the panel works without it */
  });
}

const target = document.getElementById('app')!;
if (typeof found === 'object') unreachable(target, found.unreachable);

export default typeof found === 'object' ? null : mount(App, { target });

function unreachable(el: HTMLElement, why: string): void {
  const box = document.createElement('main');
  box.style.cssText = 'max-width: 32rem; margin: 15vh auto; padding: 0 1.5rem; line-height: 1.5;';
  const h = document.createElement('h1');
  h.textContent = "Can't reach the gateway";
  const p = document.createElement('p');
  p.textContent = 'The panel loaded, but the gateway behind it gave no usable answer, so there is nothing real to show. It may be restarting, or it may not accept this sign-in.';
  const detail = document.createElement('p');
  detail.style.opacity = '0.7';
  detail.textContent = `What it said: ${why}`;
  const again = document.createElement('button');
  again.type = 'button';
  again.textContent = 'Try again';
  again.style.cssText = 'padding: 0.5rem 1rem; font: inherit; cursor: pointer;';
  again.addEventListener('click', () => location.reload());
  box.append(h, p, detail, again);
  el.replaceChildren(box);
}
