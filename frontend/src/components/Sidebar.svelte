<script lang="ts">
  import type { main } from '../../wailsjs/go/models'
  import { DeleteSession, DuplicateSession, ExportSessions, ImportSessions, ListSnippets } from '../../wailsjs/go/main/App'
  import { ui, openSession, openQuick, openMenu, confirmBox, toast, newSessionForm } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  let { reload }: { reload: () => Promise<void> } = $props()

  let quick = $state('')
  let filter = $state('')
  let collapsed = $state<Record<string, boolean>>({})

  const groups = $derived.by(() => {
    const f = filter.trim().toLowerCase()
    const out: { folder: string; items: main.SessionForm[] }[] = []
    for (const s of ui.sessions) {
      if (f && !`${s.name} ${s.host} ${s.user} ${s.folder}`.toLowerCase().includes(f)) continue
      let g = out.find((x) => x.folder === s.folder)
      if (!g) out.push((g = { folder: s.folder, items: [] }))
      g.items.push(s)
    }
    return out
  })

  function quickConnect(e: Event) {
    e.preventDefault()
    if (quick.trim()) {
      openQuick(quick.trim())
      quick = ''
    }
  }

  function edit(s: main.SessionForm) {
    ui.editing = { ...s, forwards: (s.forwards ?? []).map((f) => ({ ...f })), password: '', passphrase: '', forgetSecrets: false } as main.SessionForm
  }

  async function remove(s: main.SessionForm) {
    const n = ui.snippets.filter((x) => x.sessionId === s.id).length
    const also = n ? ` Its ${n} saved command${n > 1 ? 's' : ''} will be deleted too.` : ''
    if (!(await confirmBox('Delete session', `Delete session "${s.name}"?${also}`, 'Delete', true))) return
    try {
      await DeleteSession(s.id)
      await reload()
      if (n) ui.snippets = (await ListSnippets()) ?? []
    } catch (e) {
      toast(e)
    }
  }

  async function duplicate(s: main.SessionForm) {
    try {
      const d = await DuplicateSession(s.id)
      await reload()
      edit(d)
    } catch (e) {
      toast(e)
    }
  }

  // Export / import the session list (passwords are never exported).
  async function exportSessions(ids: string[], what: string) {
    try {
      const p = await ExportSessions(ids)
      if (p) toast(`Exported ${what} to ${p}. Passwords are not included.`, 'info')
    } catch (e) {
      toast(e)
    }
  }

  async function importSessions() {
    try {
      const r = await ImportSessions()
      if (!r) return
      await reload()
      const plural = (n: number) => `${n} session${n === 1 ? '' : 's'}`
      let msg = r.added ? `Imported ${plural(r.added)}.` : 'No new sessions to import.'
      if (r.duplicates) msg += ` ${plural(r.duplicates)} already in the list.`
      if (r.skipped?.length) msg += ` Skipped ${r.skipped.length} unusable: ${r.skipped.join('; ')}.`
      if (r.missingKeys?.length) msg += ` Key file not found on this PC for: ${r.missingKeys.join(', ')}; edit them to choose the key.`
      if (r.added) msg += ' Passwords are asked for on first connect.'
      toast(msg, r.skipped?.length || r.missingKeys?.length ? 'error' : 'info')
    } catch (e) {
      toast(e)
    }
  }

  function listMenu(e: MouseEvent) {
    openMenu(e, [
      { label: 'New session…', action: () => (ui.editing = newSessionForm()) },
      null,
      { label: 'Import sessions…', action: importSessions },
      { label: 'Export all sessions…', action: () => exportSessions([], `${ui.sessions.length} sessions`), disabled: !ui.sessions.length },
    ])
  }

  function folderMenu(e: MouseEvent, folder: string, items: main.SessionForm[]) {
    openMenu(e, [
      { label: `Export folder "${folder}"…`, action: () => exportSessions(items.map((s) => s.id), `folder "${folder}" (${items.length} sessions)`) },
    ])
  }

  function menu(e: MouseEvent, s: main.SessionForm) {
    openMenu(e, [
      { label: 'Connect', action: () => openSession(s) },
      { label: 'Edit…', action: () => edit(s) },
      { label: 'Duplicate', action: () => duplicate(s) },
      { label: 'Export…', action: () => exportSessions([s.id], `"${s.name}"`) },
      null,
      { label: 'Delete', action: () => remove(s), danger: true },
    ])
  }
</script>

<aside class="sidebar">
  <div class="brand">
    <div class="logo"><Icon name="terminal" size={18} /></div>
    <span>CirSSH</span>
    <button class="icon-btn settings-btn" title="Settings" onclick={() => (ui.showSettings = true)}><Icon name="settings" /></button>
  </div>

  <form class="quick" onsubmit={quickConnect}>
    <input type="text" placeholder="user@host:port" bind:value={quick} title="Quick connect (not saved)" spellcheck="false" />
    <button class="primary" type="submit" disabled={!quick.trim()} title="Quick connect"><Icon name="play" size={14} /></button>
  </form>

  <div class="head">
    <span>Sessions</span>
    <span class="head-btns">
      <button class="icon-btn" title="Import / export sessions" onclick={listMenu}><Icon name="more" /></button>
      <button class="icon-btn" title="New session" onclick={() => (ui.editing = newSessionForm())}><Icon name="plus" /></button>
    </span>
  </div>

  {#if ui.sessions.length > 4}
    <div class="filter">
      <Icon name="search" size={14} />
      <input type="text" placeholder="Filter" bind:value={filter} spellcheck="false" />
    </div>
  {/if}

  <div class="list">
    {#each groups as g (g.folder)}
      {#if g.folder}
        <button class="folder" onclick={() => (collapsed[g.folder] = !collapsed[g.folder])} oncontextmenu={(e) => folderMenu(e, g.folder, g.items)}>
          <span class="chev" class:open={!collapsed[g.folder]}><Icon name="chevron" size={12} /></span>
          <Icon name="folder" size={14} />
          <span class="name">{g.folder}</span>
          <span class="count">{g.items.length}</span>
        </button>
      {/if}
      {#if !g.folder || !collapsed[g.folder]}
        {#each g.items as s (s.id)}
          <div
            class="session"
            class:nested={!!g.folder}
            role="button"
            tabindex="0"
            ondblclick={() => openSession(s)}
            onkeydown={(e) => e.key === 'Enter' && openSession(s)}
            oncontextmenu={(e) => menu(e, s)}
            title="{s.user ? s.user + '@' : ''}{s.host}:{s.port} · double-click to connect"
          >
            <Icon name="server" size={15} />
            <div class="txt">
              <div class="name">{s.name}</div>
              <div class="sub addr">{s.host}{s.port !== 22 ? ':' + s.port : ''}</div>
            </div>
            <div class="actions">
              <button class="icon-btn" title="Connect" onclick={() => openSession(s)}><Icon name="play" size={13} /></button>
              <button class="icon-btn" title="Edit" onclick={() => edit(s)}><Icon name="edit" size={13} /></button>
            </div>
          </div>
        {/each}
      {/if}
    {:else}
      <div class="empty">
        {#if filter}No match.{:else}No saved sessions yet.<br />Click <b>+</b> to add one, or<br /><button class="link" onclick={importSessions}>import a session file</button>.{/if}
      </div>
    {/each}
  </div>
</aside>

<style>
  .sidebar {
    width: 250px;
    flex: none;
    background: var(--bg2);
    border-right: 1px solid var(--line);
    display: flex;
    flex-direction: column;
    min-height: 0;
  }
  .brand .settings-btn { margin-left: auto; }
  .head-btns { display: flex; gap: 2px; }
  .link { background: none; border: none; padding: 0; color: var(--accent); cursor: pointer; text-decoration: underline; }
  .link:hover { background: none !important; color: var(--text); }
  .brand {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 14px 14px 10px;
    font-weight: 600;
    font-size: 15px;
    letter-spacing: 0.3px;
  }
  .logo {
    width: 28px;
    height: 28px;
    border-radius: 7px;
    background: linear-gradient(135deg, #2f8cff, #16b6a0);
    display: grid;
    place-items: center;
    color: #fff;
  }
  .quick { display: flex; gap: 6px; padding: 4px 12px 10px; }
  .quick input { flex: 1; }
  .quick button { padding: 5px 9px; }
  .head {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 6px 8px 4px 14px;
    color: var(--muted);
    text-transform: uppercase;
    font-size: 11px;
    letter-spacing: 0.6px;
    border-top: 1px solid var(--line);
  }
  .filter { display: flex; align-items: center; gap: 6px; margin: 2px 12px 6px; color: var(--muted); }
  .filter input { flex: 1; padding: 3px 6px; }
  .list { flex: 1; overflow: auto; padding: 0 6px 10px; }
  .folder {
    width: 100%;
    background: none;
    border: none;
    color: var(--muted);
    padding: 6px 6px;
    gap: 6px;
    justify-content: flex-start;
  }
  .folder:hover { background: var(--bg3) !important; color: var(--text); }
  .folder .name { flex: 1; text-align: left; overflow: hidden; text-overflow: ellipsis; }
  .folder .count { font-size: 11px; }
  .chev { transition: transform 0.12s; display: flex; }
  .chev.open { transform: rotate(90deg); }
  .session {
    display: flex;
    align-items: center;
    gap: 9px;
    padding: 6px 6px 6px 8px;
    border-radius: var(--radius);
    cursor: default;
    color: var(--muted);
    outline: none;
  }
  .session.nested { padding-left: 26px; }
  .session:hover, .session:focus { background: var(--bg3); color: var(--text); }
  .txt { flex: 1; min-width: 0; }
  .txt .name { color: var(--text); font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .txt .sub.addr { font-family: 'Cascadia Mono', Consolas, monospace; color: var(--muted); }
  .txt .sub { font-size: 11px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .actions { display: none; }
  .session:hover .actions { display: flex; }
  .empty { color: var(--muted); padding: 16px 10px; line-height: 1.6; }
</style>
