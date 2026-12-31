<script lang="ts">
  import Sidebar from './lib/shell/Sidebar.svelte';
  import TopBar from './lib/shell/TopBar.svelte';
  import BottomBar from './lib/shell/BottomBar.svelte';
  import CommandPalette from './lib/shell/CommandPalette.svelte';
  import AssistantPanel from './lib/shell/AssistantPanel.svelte';
  import ConfirmDialog from './lib/shell/ConfirmDialog.svelte';
  import VersionBanner from './lib/shell/VersionBanner.svelte';
  import Toasts from './lib/shell/Toasts.svelte';
  import Wallpaper from './lib/shell/Wallpaper.svelte';
  import DevToolbar from './lib/shell/DevToolbar.svelte';
  import WidgetPicker from './lib/layout/WidgetPicker.svelte';
  import Home from './pages/Home.svelte';
  import Installed from './pages/Installed.svelte';
  import Backups from './pages/Backups.svelte';
  import Activity from './pages/Activity.svelte';
  import Notices from './pages/Notices.svelte';
  import Resources from './pages/Resources.svelte';
  import Security from './pages/Security.svelte';
  import Settings from './pages/Settings.svelte';
  import ThemeEditor from './pages/ThemeEditor.svelte';
  import Gallery from './pages/Gallery.svelte';
  import NotFound from './pages/NotFound.svelte';
  import Store from './pages/Store.svelte';
  import Updates from './pages/Updates.svelte';
  import Logs from './pages/Logs.svelte';
  import Storage from './pages/Storage.svelte';
  import Git from './pages/Git.svelte';
  import GitProfile from './pages/GitProfile.svelte';
  import Builds from './pages/Builds.svelte';
  import People from './pages/People.svelte';
import Vault from './pages/Vault.svelte';
  import MySignIn from './pages/MySignIn.svelte';
  import Accounts from './pages/Accounts.svelte';
  import Network from './pages/Network.svelte';
  import FileManager from './pages/FileManager.svelte';
  import FileTransfer from './pages/FileTransfer.svelte';
  import Terminal from './pages/Terminal.svelte';
  import Chat from './pages/Chat.svelte';
  import Models from './pages/Models.svelte';
  import ConnectedApps from './pages/ConnectedApps.svelte';
  import CommandLine from './pages/CommandLine.svelte';
  import { fullScreen } from './lib/shell/full.svelte';
  import { pageTitle } from './lib/shell/nav';
  import { inside } from './lib/shell/crumbs.svelte';
  import { ui, assistantModal } from './lib/state/ui.svelte';
  import { applyTheme, settings } from './lib/state/settings.svelte';
  import { activeBoard } from './lib/state/layout.svelte';
  import { mode } from './lib/api.svelte';

  let pickerOpen = $state(false);

  // Re-applies whenever any theme input changes (theme, accent, draft, density…).
  $effect(applyTheme);

  // Custom CSS goes in its own style element.
  $effect(() => {
    let el = document.getElementById('custom-css');
    if (!el) {
      el = document.createElement('style');
      el.id = 'custom-css';
      document.head.append(el);
    }
    el.textContent = settings.customCss;
  });

  $effect(() => {
    if (ui.route !== 'home') ui.editLayout = false;
  });

  const PAGES = { chat: Chat, models: Models, installed: Installed, apps: Store, updates: Updates, logs: Logs, storage: Storage, git: Git, 'git-profile': GitProfile, builds: Builds, backups: Backups, activity: Activity, notices: Notices, resources: Resources, security: Security, people: People, vault: Vault, 'my-sign-in': MySignIn, accounts: Accounts, network: Network, files: FileTransfer, 'file-manager': FileManager, terminal: Terminal, settings: Settings, 'connected-apps': ConnectedApps, 'command-line': CommandLine, 'theme-editor': ThemeEditor, gallery: Gallery };
  const Page = $derived(PAGES[ui.route as keyof typeof PAGES] ?? NotFound);
  const Full = $derived(fullScreen());

  // Each page names its tab, so tabs, history and bookmarks can be told apart.
  // What takes the whole screen (setup) names its own.
  $effect(() => {
    if (!Full) document.title = pageTitle(ui.route, mode.server, inside.path);
  });
</script>

<Wallpaper />
{#if Full}<Full />{:else}
<!-- Everything the assistant panel covers is inert while it is a modal. The panel,
     confirmation dialog, palette and toasts are outside this wrapper so they stay usable. -->
<div class="behind" inert={assistantModal()}>
<a class="skip" href="#main">Skip to content</a>

<div class="app" class:phone={ui.device === 'phone'} class:assistant={ui.assistantOpen}>
  {#if ui.device !== 'phone'}<Sidebar collapsed={ui.device === 'tablet'} />{/if}
  <div class="col">
    <TopBar />
    <VersionBanner />
    <main id="main" class:board={ui.route === 'home' && !!activeBoard()} class:wide={ui.route === 'file-manager'}>
      {#key ui.route}
        <div class="page">
          {#if ui.route === 'home'}<Home onAddWidget={() => (pickerOpen = true)} />{:else}<Page />{/if}
        </div>
      {/key}
    </main>
  </div>
</div>

{#if ui.device === 'phone'}<BottomBar />{/if}
</div>
<AssistantPanel />
<CommandPalette />
{/if}
<ConfirmDialog />
<WidgetPicker bind:open={pickerOpen} />
<Toasts />
{#if !mode.live}<DevToolbar />{/if}

<style>
  .behind { display: contents; }
  .app { display: flex; min-height: 100dvh; transition: padding-right var(--dur-2) var(--ease); }
  @media (min-width: 1100px) { .app.assistant { padding-right: 420px; } }
  .col { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  main { flex: 1; padding: 32px 32px 48px; max-width: 1144px; width: 100%; margin: 0 auto; }
  main.board { max-width: 1680px; }
  main.wide { max-width: none; padding: 20px 24px 24px; }
  @media (max-width: 1099px) { main { padding: 24px 24px 40px; } }
  .phone main { padding: 20px 16px calc(96px + env(safe-area-inset-bottom)); }
  .page { animation: enter var(--dur-3) var(--ease); }
  @keyframes enter { from { opacity: 0; transform: translateY(6px); } }
  .skip { position: absolute; left: -9999px; top: 8px; z-index: 100; padding: 8px 12px; background: var(--accent); color: var(--on-accent); border-radius: var(--radius-sm); }
  .skip:focus { left: 8px; }
</style>
