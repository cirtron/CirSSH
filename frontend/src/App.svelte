<script lang="ts">
  import { onMount } from 'svelte'
  import { ListSessions, Upload, GetSettings, ListSnippets, AIConfig } from '../wailsjs/go/main/App'
  import { applyAIEvent, type AIEvent } from './lib/ai.svelte'
  import { EventsOn, OnFileDrop } from '../wailsjs/runtime/runtime'
  import { ui, closeTab, toast, newSessionForm, type Prompt } from './lib/state.svelte'
  import Sidebar from './components/Sidebar.svelte'
  import SessionDialog from './components/SessionDialog.svelte'
  import SettingsDialog from './components/SettingsDialog.svelte'
  import SnippetDialog from './components/SnippetDialog.svelte'
  import PromptDialog from './components/PromptDialog.svelte'
  import Dialog from './components/Dialog.svelte'
  import ContextMenu from './components/ContextMenu.svelte'
  import Toasts from './components/Toasts.svelte'
  import TabView from './components/TabView.svelte'
  import Icon from './components/Icon.svelte'

  async function reload() {
    try {
      ui.sessions = (await ListSessions()) ?? []
    } catch (e) {
      toast(e)
    }
  }

  // Progress of server files opened with Edit (see internal/edit).
  interface EditEvent { remote: string; local: string; state: string; error: string }
  function editUpdate(tabId: string, e: EditEvent) {
    const name = e.remote.split('/').pop()
    const where = ui.tabs.length > 1 ? ` (${ui.tabs.find((t) => t.id === tabId)?.title ?? ''})` : ''
    if (e.state === 'uploaded') toast(`Saved ${name} to the server${where}`, 'info')
    else if (e.state === 'skipped') toast(`${name} was not uploaded: the server copy was kept${where}`, 'info')
    else if (e.state === 'error') toast(`Could not upload ${name}${where}: ${e.error}`)
  }

  onMount(() => {
    reload()
    GetSettings().then((s) => (ui.settings = s)).catch(toast)
    ListSnippets().then((l) => (ui.snippets = l ?? [])).catch(toast)
    AIConfig().then((c) => (ui.aiConfig = c)).catch(toast)
    const offs = [
      EventsOn('prompt', (p: Prompt) => ui.prompts.push(p)),
      EventsOn('prompt:cancel', (id: string) => {
        const i = ui.prompts.findIndex((p) => p.id === id)
        if (i >= 0) ui.prompts.splice(i, 1)
      }),
      EventsOn('sessions:changed', reload),
      EventsOn('edit:update', editUpdate),
      EventsOn('ai:event', (tabId: string, e: AIEvent) => applyAIEvent(tabId, e)),
    ]

    // Files dropped from Windows Explorer: upload to the remote folder under the cursor.
    OnFileDrop((x, y, paths) => {
      const el = document.elementFromPoint(x, y) as HTMLElement | null
      const zone = el?.closest('[data-drop-dir]') as HTMLElement | null
      const tabEl = el?.closest('[data-drop-tab]') as HTMLElement | null
      const tabId = tabEl?.dataset.dropTab
      const dir = zone?.dataset.dropDir
      if (!paths?.length) return
      if (!tabId || !dir) {
        toast('Drop files on the server file pane or the terminal of a connected tab to upload them.', 'info')
        return
      }
      Upload(tabId, paths, dir).catch(toast)
    }, false)

    return () => offs.forEach((f) => f())
  })

  function keydown(e: KeyboardEvent) {
    // Ctrl+Tab / Ctrl+Shift+Tab switch tabs; Ctrl+Shift+W closes the tab.
    if (e.ctrlKey && e.key === 'Tab' && ui.tabs.length) {
      const i = ui.tabs.findIndex((t) => t.id === ui.active)
      const n = (i + (e.shiftKey ? -1 : 1) + ui.tabs.length) % ui.tabs.length
      ui.active = ui.tabs[n].id
      e.preventDefault()
    } else if (e.ctrlKey && e.shiftKey && e.code === 'KeyW' && ui.active) {
      closeTab(ui.active)
      e.preventDefault()
    }
  }

  function middleClose(e: MouseEvent, id: string) {
    if (e.button === 1) {
      e.preventDefault()
      closeTab(id)
    }
  }
</script>

<svelte:window onkeydown={keydown} />

<div class="app">
  <Sidebar {reload} />

  <main>
    {#if ui.tabs.length}
      <div class="tabs" role="tablist">
        {#each ui.tabs as t (t.id)}
          <div
            class="tab"
            class:on={t.id === ui.active}
            role="tab"
            tabindex="0"
            aria-selected={t.id === ui.active}
            onclick={() => (ui.active = t.id)}
            onkeydown={(e) => e.key === 'Enter' && (ui.active = t.id)}
            onauxclick={(e) => middleClose(e, t.id)}
            title={t.error || t.title}
          >
            <span class="dot {t.status}"></span>
            <span class="tt">{t.title}</span>
            <button class="icon-btn close" title="Close (Ctrl+Shift+W)" onclick={(e) => { e.stopPropagation(); closeTab(t.id) }}><Icon name="x" size={12} /></button>
          </div>
        {/each}
      </div>
    {/if}

    <div class="stage">
      {#each ui.tabs as t (t.id)}
        <TabView tab={t} active={t.id === ui.active} />
      {/each}

      {#if !ui.tabs.length}
        <div class="welcome">
          <div class="logo"><Icon name="terminal" size={40} /></div>
          <h1>CirSSH</h1>
          <p>SSH terminal and SFTP file transfer</p>
          <div class="btns">
            <button class="primary" onclick={() => (ui.editing = newSessionForm())}><Icon name="plus" size={14} />New session</button>
          </div>
          <ul>
            <li>Double-click a saved session, or type <code>user@host</code> in Quick connect.</li>
            <li>Drag files between the <b>This PC</b> and <b>Server</b> panes, or drop them from Explorer.</li>
            <li>Select text to copy it · right-click or <code>Ctrl+Shift+V</code> to paste.</li>
            <li>Double-click a file in the <b>Server</b> pane to edit it in Notepad — every save uploads it.</li>
            <li><code>Ctrl+Shift+F</code> finds text in the terminal · <code>Ctrl</code> + mouse wheel changes the font size.</li>
            <li>Save commands you use often under <b>Commands</b> (<code>Ctrl+Shift+Space</code>) and send them with one click.</li>
            <li>The <b>AI</b> assistant (<code>Ctrl+Shift+A</code>) can investigate and fix a server for you; changes wait for your approval.</li>
          </ul>
        </div>
      {/if}
    </div>
  </main>
</div>

{#if ui.editing}<SessionDialog {reload} />{/if}
{#if ui.snippetEdit}<SnippetDialog />{/if}
{#if ui.showSettings}<SettingsDialog />{/if}
{#if ui.prompts.length}
  {#key ui.prompts[0].id}<PromptDialog prompt={ui.prompts[0]} />{/key}
{/if}
{#if ui.dialog}{#key ui.dialog}<Dialog d={ui.dialog} />{/key}{/if}
{#if ui.menu}{#key ui.menu}<ContextMenu m={ui.menu} />{/key}{/if}
<Toasts />

<style>
  .app { display: flex; height: 100%; }
  main { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .tabs { display: flex; gap: 2px; padding: 6px 8px 0; background: var(--bg); border-bottom: 1px solid var(--line); overflow-x: auto; flex: none; }
  .tab {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 6px 6px 6px 12px;
    border-radius: 6px 6px 0 0;
    background: var(--bg2);
    color: var(--muted);
    max-width: 220px;
    cursor: default;
    border: 1px solid transparent;
    border-bottom: none;
    outline: none;
  }
  .tab.on { background: var(--bg2); color: var(--text); border-color: var(--line); box-shadow: inset 0 2px 0 var(--accent); }
  .tab:not(.on) { background: transparent; }
  .tab:not(.on):hover { background: var(--bg2); }
  .tt { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--muted); flex: none; }
  .dot.connected { background: var(--ok); }
  .dot.connecting { background: var(--warn); }
  .dot.error, .dot.closed { background: var(--err); }
  .close { padding: 2px; }
  .stage { flex: 1; position: relative; min-height: 0; }
  .welcome { position: absolute; inset: 0; display: flex; flex-direction: column; align-items: center; justify-content: center; color: var(--muted); gap: 6px; }
  .welcome .logo { width: 76px; height: 76px; border-radius: 18px; background: linear-gradient(135deg, #2f8cff, #16b6a0); color: #fff; display: grid; place-items: center; margin-bottom: 6px; }
  .welcome h1 { margin: 0; color: var(--text); font-weight: 600; font-size: 26px; }
  .welcome p { margin: 0 0 12px; }
  .welcome ul { margin: 18px 0 0; padding: 0; list-style: none; line-height: 2; text-align: center; }
  code { font-family: var(--mono); background: var(--bg3); padding: 1px 5px; border-radius: 3px; }
</style>
