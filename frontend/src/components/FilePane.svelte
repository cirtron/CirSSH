<script lang="ts">
  import type { localfs } from '../../wailsjs/go/models'
  import * as App from '../../wailsjs/go/main/App'
  import { ClipboardSetText } from '../../wailsjs/runtime/runtime'
  import { ui, toast, askText, confirmBox, openMenu, type MenuItem } from '../lib/state.svelte'
  import { size, date, octal, remoteJoin } from '../lib/format'
  import Icon from './Icon.svelte'

  const DND = 'application/x-cirssh'

  let {
    kind,
    tabId = '',
    path = $bindable(''),
    disabled = false,
    onTransfer,
  }: {
    kind: 'local' | 'remote'
    tabId?: string
    path?: string
    disabled?: boolean
    onTransfer: (paths: string[], targetDir?: string) => void // send to the other side
  } = $props()

  let listing = $state<localfs.Listing | null>(null)
  let loading = $state(false)
  let error = $state('')
  let selected = $state<string[]>([])
  let anchor = -1
  let pathInput = $state('')
  let sortKey = $state<'name' | 'size' | 'modTime'>('name')
  let sortDir = $state(1)
  let dropHover = $state(false)
  let listEl: HTMLDivElement | undefined = $state()

  const isWinDriveRoot = (p: string) => /^[A-Za-z]:\\?$/.test(p)
  const showUp = $derived(!!listing && listing.path !== '' && (listing.parent !== '' || (kind === 'local' && isWinDriveRoot(listing.path))))

  const rows = $derived.by(() => {
    const es = [...(listing?.entries ?? [])]
    es.sort((a, b) => {
      if (a.isDir !== b.isDir) return a.isDir ? -1 : 1
      let c = 0
      if (sortKey === 'size') c = a.size - b.size
      else if (sortKey === 'modTime') c = a.modTime - b.modTime
      if (c === 0) c = a.name.localeCompare(b.name, undefined, { sensitivity: 'base', numeric: true })
      return c * sortDir
    })
    return es
  })

  const summary = $derived.by(() => {
    if (!listing) return ''
    const sel = rows.filter((e) => selected.includes(e.path))
    if (sel.length) return `${sel.length} selected · ${size(sel.reduce((s, e) => s + e.size, 0))}`
    const files = rows.filter((e) => !e.isDir)
    return `${rows.length - files.length} folders, ${files.length} files · ${size(files.reduce((s, e) => s + e.size, 0))}`
  })

  export async function refresh() {
    await load(listing?.path ?? path)
  }

  async function load(p: string) {
    if (disabled) return
    loading = true
    try {
      const l = kind === 'local' ? await App.LocalList(p) : await App.RemoteList(tabId, p)
      const changed = l.path !== listing?.path
      listing = l
      error = ''
      path = l.path
      pathInput = l.path
      selected = changed ? [] : selected.filter((s) => l.entries.some((e) => e.path === s))
      if (changed) listEl?.scrollTo(0, 0)
    } catch (e) {
      error = String(e)
      pathInput = listing?.path ?? p
      if (listing) path = listing.path
    } finally {
      loading = false
    }
  }

  // Load when the bound path changes from outside (e.g. on connect).
  $effect(() => {
    const p = path
    if (!disabled && p !== listing?.path) load(p)
  })

  function goUp() {
    if (!listing) return
    load(listing.parent)
  }

  async function home() {
    if (kind === 'local') load(await App.LocalHome())
    else load('.')
  }

  function join(dir: string, name: string): Promise<string> {
    return kind === 'local' ? App.LocalJoin(dir, name) : Promise.resolve(remoteJoin(dir, name))
  }

  function clickRow(e: MouseEvent, i: number, entry: localfs.Entry) {
    if (e.ctrlKey || e.metaKey) {
      selected = selected.includes(entry.path) ? selected.filter((p) => p !== entry.path) : [...selected, entry.path]
      anchor = i
    } else if (e.shiftKey && anchor >= 0) {
      const [a, b] = [Math.min(anchor, i), Math.max(anchor, i)]
      selected = rows.slice(a, b + 1).map((r) => r.path)
    } else {
      selected = [entry.path]
      anchor = i
    }
  }

  function activate(entry: localfs.Entry) {
    if (entry.isDir) load(entry.path)
    else if (kind === 'local') App.LocalOpen(entry.path)
    else if (ui.settings.dblClickEdit) edit(entry)
    else onTransfer([entry.path])
  }

  // Open a server file in the local editor; it is uploaded back on every save.
  function edit(entry: localfs.Entry) {
    if (kind !== 'remote' || entry.isDir) return
    App.EditRemote(tabId, entry.path).catch(toast)
  }

  function selectedEntries(): localfs.Entry[] {
    return rows.filter((e) => selected.includes(e.path))
  }

  async function mkdir() {
    if (!listing?.path) return
    const name = await askText('New folder', `Create a folder in ${listing.path}`, 'New folder', 'Create')
    if (!name?.trim()) return
    try {
      const p = await join(listing.path, name.trim())
      kind === 'local' ? await App.LocalMkdir(p) : await App.RemoteMkdir(tabId, p)
      await refresh()
      selected = [p]
    } catch (e) {
      toast(e)
    }
  }

  async function rename(entry?: localfs.Entry) {
    entry ??= selectedEntries()[0]
    if (!entry || !listing) return
    const name = await askText('Rename', '', entry.name, 'Rename')
    if (!name?.trim() || name === entry.name) return
    try {
      const to = await join(listing.path, name.trim())
      kind === 'local' ? await App.LocalRename(entry.path, to) : await App.RemoteRename(tabId, entry.path, to)
      await refresh()
      selected = [to]
    } catch (e) {
      toast(e)
    }
  }

  async function remove() {
    const es = selectedEntries()
    if (!es.length) return
    const what = es.length === 1 ? `"${es[0].name}"` : `${es.length} items`
    const where = kind === 'local' ? 'from this PC' : 'from the server'
    const dirs = es.some((e) => e.isDir) ? '\nFolders are deleted with everything inside them.' : ''
    if (!(await confirmBox('Delete', `Permanently delete ${what} ${where}?${dirs}`, 'Delete', true))) return
    try {
      kind === 'local' ? await App.LocalDelete(es.map((e) => e.path)) : await App.RemoteDelete(tabId, es.map((e) => e.path))
    } catch (e) {
      toast(e)
    }
    await refresh()
  }

  async function chmod(entry?: localfs.Entry) {
    entry ??= selectedEntries()[0]
    if (!entry) return
    const mode = await askText('Permissions', `Octal mode for ${entry.name} (e.g. 644, 755, 600)`, octal(entry.mode), 'Apply')
    if (!mode) return
    if (!/^[0-7]{3,4}$/.test(mode.trim())) return toast('Mode must be 3 or 4 octal digits, e.g. 755')
    try {
      await App.RemoteChmod(tabId, entry.path, mode.trim())
      await refresh()
    } catch (e) {
      toast(e)
    }
  }

  function transferSelected() {
    const ps = selected.length ? selected : []
    if (ps.length) onTransfer(ps)
  }

  function rowMenu(e: MouseEvent, entry: localfs.Entry) {
    if (!selected.includes(entry.path)) selected = [entry.path]
    const many = selected.length > 1
    const items: (MenuItem | null)[] = []
    if (entry.isDir) items.push({ label: 'Open', action: () => activate(entry), disabled: many })
    else if (kind === 'local') items.push({ label: 'Open with default app', action: () => activate(entry), disabled: many })
    else items.push({ label: 'Edit (F4)', action: () => edit(entry), disabled: many })
    items.push(
      { label: kind === 'local' ? 'Upload to server' : 'Download to PC', action: transferSelected },
      null,
    )
    items.push(
      { label: 'Rename…', action: () => rename(entry), disabled: many },
    )
    if (kind === 'remote') items.push({ label: 'Permissions…', action: () => chmod(entry), disabled: many })
    items.push(
      { label: 'Copy path', action: () => ClipboardSetText(selected.join('\n')) },
      { label: 'Delete', action: remove, danger: true },
      null,
      { label: 'New folder…', action: mkdir },
      { label: 'Refresh', action: refresh },
    )
    openMenu(e, items)
  }

  function blankMenu(e: MouseEvent) {
    selected = []
    const items: (MenuItem | null)[] = [
      { label: 'New folder…', action: mkdir, disabled: !listing?.path },
      { label: 'Refresh', action: refresh },
      { label: 'Copy folder path', action: () => ClipboardSetText(listing?.path ?? '') },
    ]
    if (kind === 'local' && listing?.path) items.push({ label: 'Open in Explorer', action: () => App.LocalOpen(listing!.path) })
    openMenu(e, items)
  }

  function keydown(e: KeyboardEvent) {
    if ((e.target as HTMLElement).tagName === 'INPUT') return
    if (e.key === 'Delete') remove()
    else if (e.key === 'F2') rename()
    else if (e.key === 'F4' && kind === 'remote') {
      const s = selectedEntries()
      if (s.length === 1) edit(s[0])
    }
    else if (e.key === 'F5') refresh()
    else if (e.key === 'Backspace' && showUp) goUp()
    else if (e.key === 'Enter') {
      const s = selectedEntries()
      if (s.length === 1) activate(s[0])
      else if (s.length > 1) transferSelected()
    } else if (e.key === 'a' && (e.ctrlKey || e.metaKey)) {
      selected = rows.map((r) => r.path)
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      const cur = rows.findIndex((r) => r.path === selected[selected.length - 1])
      const n = Math.max(0, Math.min(rows.length - 1, cur + (e.key === 'ArrowDown' ? 1 : -1)))
      if (rows[n]) {
        selected = [rows[n].path]
        anchor = n
        listEl?.querySelectorAll('.row')[n + (showUp ? 1 : 0)]?.scrollIntoView({ block: 'nearest' })
      }
    } else return
    e.preventDefault()
  }

  // Drag & drop between panes.
  function dragStart(e: DragEvent, entry: localfs.Entry) {
    if (!selected.includes(entry.path)) selected = [entry.path]
    e.dataTransfer!.setData(DND, JSON.stringify({ kind, tabId, paths: selected }))
    e.dataTransfer!.effectAllowed = 'copy'
  }
  function dragOver(e: DragEvent) {
    if (e.dataTransfer?.types.includes(DND)) {
      e.preventDefault()
      e.dataTransfer.dropEffect = 'copy'
      dropHover = true
    }
  }
  function drop(e: DragEvent, targetDir?: string) {
    dropHover = false
    const raw = e.dataTransfer?.getData(DND)
    if (!raw) return
    e.preventDefault()
    e.stopPropagation()
    const d = JSON.parse(raw) as { kind: string; tabId: string; paths: string[] }
    if (d.kind === kind) return // same side: nothing to transfer
    onTransfer(d.paths, targetDir ?? listing?.path)
  }

  function sortBy(k: typeof sortKey) {
    if (sortKey === k) sortDir = -sortDir
    else {
      sortKey = k
      sortDir = 1
    }
  }
</script>

<div
  class="pane"
  class:drop={dropHover}
  role="region"
  aria-label="{kind} files"
  ondragover={dragOver}
  ondragleave={() => (dropHover = false)}
  ondrop={(e) => drop(e)}
  data-drop-tab={kind === 'remote' ? tabId : undefined}
  data-drop-dir={kind === 'remote' ? listing?.path : undefined}
  style={kind === 'remote' ? '--wails-drop-target: drop' : '--wails-drop-target: none'}
>
  <div class="bar">
    <span class="side">{kind === 'local' ? 'This PC' : 'Server'}</span>
    <button class="icon-btn" title="Up (Backspace)" disabled={!showUp || disabled} onclick={goUp}><Icon name="up" /></button>
    <button class="icon-btn" title="Home" disabled={disabled} onclick={home}><Icon name="home" /></button>
    <button class="icon-btn" title="Refresh (F5)" disabled={disabled} onclick={refresh}><Icon name="refresh" /></button>
    <button class="icon-btn" title="New folder" disabled={disabled || !listing?.path} onclick={mkdir}><Icon name="newfolder" /></button>
    <button class="icon-btn" title="Delete (Del)" disabled={disabled || !selected.length} onclick={remove}><Icon name="trash" /></button>
    <form class="path" onsubmit={(e) => { e.preventDefault(); load(pathInput.trim()) }}>
      <input type="text" bind:value={pathInput} spellcheck="false" disabled={disabled} title={pathInput} />
    </form>
    <button
      class="xfer"
      title={kind === 'local' ? 'Upload selected to server' : 'Download selected to PC'}
      disabled={disabled || !selected.length}
      onclick={transferSelected}
    >
      <Icon name={kind === 'local' ? 'upload' : 'download'} size={14} />{kind === 'local' ? 'Upload' : 'Download'}
    </button>
  </div>

  <div class="head">
    <button class="c-name" onclick={() => sortBy('name')}>Name {sortKey === 'name' ? (sortDir > 0 ? '▲' : '▼') : ''}</button>
    <button class="c-size" onclick={() => sortBy('size')}>Size {sortKey === 'size' ? (sortDir > 0 ? '▲' : '▼') : ''}</button>
    <button class="c-date" onclick={() => sortBy('modTime')}>Modified {sortKey === 'modTime' ? (sortDir > 0 ? '▲' : '▼') : ''}</button>
    {#if kind === 'remote'}<span class="c-mode">Rights</span>{/if}
  </div>

  <!-- svelte-ignore a11y_no_noninteractive_tabindex -->
  <div class="list" bind:this={listEl} tabindex="0" role="listbox" aria-multiselectable="true" onkeydown={keydown}
    oncontextmenu={(e) => !disabled && blankMenu(e)} onclick={(e) => e.target === listEl && (selected = [])}>
    {#if disabled}
      <div class="msg">{kind === 'remote' ? 'Not connected' : ''}</div>
    {:else if error && !listing}
      <div class="msg err">{error}</div>
    {:else}
      {#if showUp}
        <div class="row" role="option" tabindex="-1" aria-selected="false" ondblclick={goUp} ondragover={dragOver} ondrop={(e) => drop(e, listing!.parent || undefined)}>
          <span class="c-name"><Icon name="up" size={15} /><span class="nm">..</span></span>
        </div>
      {/if}
      {#each rows as e, i (e.path)}
        <!-- svelte-ignore a11y_click_events_have_key_events (keyboard handled on the list) -->
        <div
          class="row"
          tabindex="-1"
          class:sel={selected.includes(e.path)}
          role="option"
          aria-selected={selected.includes(e.path)}
          draggable="true"
          ondragstart={(ev) => dragStart(ev, e)}
          ondragover={e.isDir ? dragOver : undefined}
          ondrop={e.isDir ? (ev) => drop(ev, e.path) : undefined}
          data-drop-dir={kind === 'remote' && e.isDir ? e.path : undefined}
          onclick={(ev) => clickRow(ev, i, e)}
          ondblclick={() => activate(e)}
          oncontextmenu={(ev) => rowMenu(ev, e)}
          title={e.name}
        >
          <span class="c-name">
            <span class="ic" class:dir={e.isDir}><Icon name={e.name.match(/^[A-Z]:\\$/) ? 'drive' : e.isDir ? 'folder' : e.isLink ? 'link' : 'file'} size={15} /></span>
            <span class="nm">{e.name}</span>
          </span>
          <span class="c-size">{e.isDir ? '' : size(e.size)}</span>
          <span class="c-date">{date(e.modTime)}</span>
          {#if kind === 'remote'}<span class="c-mode">{e.mode}</span>{/if}
        </div>
      {/each}
      {#if !rows.length && !loading}<div class="msg">Empty folder</div>{/if}
    {/if}
  </div>

  <div class="foot">
    {#if loading}<span>Loading…</span>{:else if error}<span class="err" title={error}>{error}</span>{:else}<span>{summary}</span>{/if}
  </div>
</div>

<style>
  .pane {
    flex: 1;
    min-width: 0;
    display: flex;
    flex-direction: column;
    background: var(--bg);
    border: 1px solid var(--line);
    border-radius: 6px;
    overflow: hidden;
  }
  .pane.drop { outline: 2px dashed var(--accent); outline-offset: -3px; }
  .bar { display: flex; align-items: center; gap: 2px; padding: 4px 6px; background: var(--bg2); border-bottom: 1px solid var(--line); }
  .side { font-weight: 600; font-size: 12px; color: var(--muted); padding: 0 8px 0 4px; white-space: nowrap; }
  .path { flex: 1; min-width: 60px; margin: 0 4px; display: flex; }
  .path input { flex: 1; padding: 3px 8px; font-family: var(--mono); font-size: 12px; }
  .xfer { padding: 3px 10px; }
  .head, .row { display: grid; grid-template-columns: minmax(120px, 1fr) 80px 128px; align-items: center; gap: 8px; padding: 0 10px; }
  .pane:has(.c-mode) .head, .pane:has(.c-mode) .row { grid-template-columns: minmax(120px, 1fr) 80px 128px 86px; }
  .head { height: 26px; border-bottom: 1px solid var(--line); color: var(--muted); font-size: 12px; }
  .head button { background: none; border: none; padding: 0; color: inherit; justify-content: flex-start; }
  .head .c-size { justify-content: flex-end; }
  .list { flex: 1; overflow: auto; outline: none; min-height: 0; }
  .row { height: 24px; cursor: default; white-space: nowrap; }
  .row:hover { background: var(--bg3); }
  .row.sel { background: #1f4f80; }
  .list:focus .row.sel { background: var(--accent2); }
  .c-name { display: flex; align-items: center; gap: 7px; min-width: 0; }
  .nm { overflow: hidden; text-overflow: ellipsis; }
  .ic { color: var(--muted); display: flex; }
  .ic.dir { color: #e8b94d; }
  .c-size { text-align: right; color: var(--muted); font-variant-numeric: tabular-nums; }
  .c-date, .c-mode { color: var(--muted); font-variant-numeric: tabular-nums; overflow: hidden; }
  .c-mode { font-family: var(--mono); font-size: 11px; }
  .msg { color: var(--muted); padding: 20px; text-align: center; }
  .err { color: var(--err); }
  .foot { height: 22px; padding: 0 10px; display: flex; align-items: center; font-size: 11px; color: var(--muted); border-top: 1px solid var(--line); background: var(--bg2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
</style>
