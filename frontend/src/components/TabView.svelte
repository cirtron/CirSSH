<script lang="ts">
  import { onMount, onDestroy, tick } from 'svelte'
  import { Terminal } from '@xterm/xterm'
  import { FitAddon } from '@xterm/addon-fit'
  import { WebLinksAddon } from '@xterm/addon-web-links'
  import { SearchAddon, type ISearchOptions } from '@xterm/addon-search'
  import * as App from '../../wailsjs/go/main/App'
  import { EventsOn, BrowserOpenURL, ClipboardGetText, ClipboardSetText } from '../../wailsjs/runtime/runtime'
  import type { transfer } from '../../wailsjs/go/models'
  import { ui, toast, setFontSize, defaultSettings, newSnippet, type Tab } from '../lib/state.svelte'
  import type { store } from '../../wailsjs/go/models'
  import { themeOf, defaultFont } from '../lib/themes'
  import { b64ToBytes } from '../lib/format'
  import FilePane from './FilePane.svelte'
  import TransferList from './TransferList.svelte'
  import SnippetMenu from './SnippetMenu.svelte'
  import AIPanel from './AIPanel.svelte'
  import { waitingCount, aiTab } from '../lib/ai.svelte'
  import Icon from './Icon.svelte'

  let { tab, active }: { tab: Tab; active: boolean } = $props()
  // svelte-ignore state_referenced_locally
  aiTab(tab.id) // create the AI state now: $derived reads below must not create it

  let termEl: HTMLDivElement
  let bodyEl: HTMLDivElement
  let term: Terminal
  let fit: FitAddon
  let search: SearchAddon

  // Find in terminal (Ctrl+Shift+F).
  let searchOpen = $state(false)
  let searchText = $state('')
  let caseSensitive = $state(false)
  let results = $state<{ resultIndex: number; resultCount: number } | null>(null)
  let searchInput: HTMLInputElement | undefined = $state()
  const decorations: ISearchOptions['decorations'] = {
    matchBackground: '#6b5513', matchBorder: '#e5b04a', matchOverviewRuler: '#e5b04a',
    activeMatchBackground: '#d98a00', activeMatchBorder: '#ffd06b', activeMatchColorOverviewRuler: '#ffd06b',
  }
  let snipOpen = $state(false) // saved-commands menu (Ctrl+Shift+Space)
  let showAI = $state(false) // AI assistant panel (Ctrl+Shift+A)
  let aiWidth = $state(Math.max(320, Math.min(900, Number(localStorage.getItem('cirssh.aiWidth')) || 420)))
  let aiPanel: AIPanel | undefined = $state()
  let mainEl: HTMLDivElement
  let showFiles = $state(false) // file panes start hidden; toggle with the Files button or Ctrl+Shift+E
  let split = $state(55) // % of height for the terminal
  let localPath = $state('')
  let remotePath = $state('')
  let localPane: FilePane | undefined = $state()
  let remotePane: FilePane | undefined = $state()
  const offs: (() => void)[] = []
  let ro: ResizeObserver
  let refreshTimer = { local: 0, remote: 0 }

  const connected = $derived(tab.status === 'connected')
  const sftp = $derived(connected && !!tab.info && !tab.info.sftpError)
  const activeJobs = $derived((ui.jobs[tab.id] ?? []).filter((j) => j.state === 'running' || j.state === 'queued').length)

  onMount(() => {
    const st = ui.settings
    term = new Terminal({
      fontFamily: st.fontFamily || defaultFont,
      fontSize: st.fontSize,
      cursorBlink: st.cursorBlink,
      scrollback: st.scrollback,
      allowProposedApi: true, // search highlights use decorations
      theme: themeOf(st.theme, st.colors),
    })
    fit = new FitAddon()
    term.loadAddon(fit)
    search = new SearchAddon()
    term.loadAddon(search)
    search.onDidChangeResults((r) => (results = r))
    term.loadAddon(new WebLinksAddon((_e, url) => BrowserOpenURL(url)))
    term.open(termEl)
    fit.fit()

    // Copy on select (PuTTY style) — only for mouse selections, so search matches don't replace the clipboard.
    termEl.addEventListener('mouseup', () =>
      setTimeout(() => {
        if (ui.settings.copyOnSelect && term.hasSelection()) ClipboardSetText(term.getSelection())
      }),
    )
    // Ctrl + mouse wheel changes the font size (all tabs) instead of scrolling or zooming the page.
    termEl.addEventListener(
      'wheel',
      (e) => {
        if (!e.ctrlKey) return
        e.preventDefault()
        e.stopPropagation()
        setFontSize(ui.settings.fontSize + (e.deltaY < 0 ? 1 : -1))
      },
      { passive: false, capture: true },
    )
    // Ctrl+Shift+C / Ctrl+Shift+V, Shift+Insert; Ctrl+Shift+F find; Ctrl+Shift+E files;
    // Ctrl+Shift+Space saved commands; Ctrl+= / Ctrl+- / Ctrl+0 font size.
    term.attachCustomKeyEventHandler((e) => {
      if (e.type !== 'keydown') return true
      if (e.ctrlKey && e.shiftKey && e.code === 'KeyC') {
        const s = term.getSelection()
        if (s) ClipboardSetText(s)
        return false
      }
      if (e.ctrlKey && e.shiftKey && e.code === 'KeyF') {
        e.preventDefault()
        openSearch()
        return false
      }
      if (e.ctrlKey && e.shiftKey && e.code === 'Space') {
        e.preventDefault()
        snipOpen = !snipOpen
        return false
      }
      if (e.ctrlKey && e.shiftKey && e.code === 'KeyE') {
        e.preventDefault()
        toggleFiles()
        return false
      }
      if (e.ctrlKey && e.shiftKey && e.code === 'KeyA') {
        e.preventDefault()
        toggleAI()
        return false
      }
      if (e.ctrlKey && !e.altKey) {
        const step = e.code === 'Equal' || e.code === 'NumpadAdd' ? 1 : e.code === 'Minus' || e.code === 'NumpadSubtract' ? -1 : 0
        if (step || e.code === 'Digit0' || e.code === 'Numpad0') {
          e.preventDefault()
          setFontSize(step ? ui.settings.fontSize + step : defaultSettings().fontSize)
          return false
        }
      }
      if (e.key === 'F3' && searchText) {
        e.preventDefault()
        e.shiftKey ? findPrev() : findNext()
        return false
      }
      if ((e.ctrlKey && e.shiftKey && e.code === 'KeyV') || (e.shiftKey && e.code === 'Insert')) {
        e.preventDefault() // otherwise the browser's own paste event makes xterm paste a second time
        paste()
        return false
      }
      return true
    })
    term.onData((d) => {
      if (lsStep === 'waiting') lsStep = 'done' // the user is typing: leave the shell alone
      if (tab.status === 'connected') send(d)
      else if ((tab.status === 'closed' || tab.status === 'error') && d === '\r') connect()
    })
    term.onResize(({ cols, rows }) => {
      if (tab.status === 'connected') App.TermResize(tab.id, cols, rows).catch(() => {})
    })

    offs.push(EventsOn('term:data:' + tab.id, (b64: string) => output(b64ToBytes(b64))))
    offs.push(
      EventsOn('conn:closed', (id: string, msg: string) => {
        if (id !== tab.id || tab.status !== 'connected') return
        tab.status = 'closed'
        term.write(`\r\n\x1b[33m[Disconnected${msg ? ': ' + msg : ''}] Press Enter or click Reconnect.\x1b[0m\r\n`)
      }),
    )
    offs.push(
      EventsOn('transfer:update', (id: string, j: transfer.Job) => {
        if (id !== tab.id) return
        if (!ui.jobs[tab.id]) ui.jobs[tab.id] = []
        const list = ui.jobs[tab.id] // the reactive proxy, not the raw array
        const i = list.findIndex((x) => x.id === j.id)
        if (i >= 0) list[i] = j
        else list.push(j)
        if (j.state === 'done' || j.state === 'error' || j.state === 'canceled') {
          if (j.state === 'error') toast(`${j.direction === 'upload' ? 'Upload' : 'Download'} of ${j.name} failed: ${j.error}`)
          scheduleRefresh(j.direction === 'upload' ? 'remote' : 'local')
        }
      }),
    )

    ro = new ResizeObserver(() => fitNow())
    ro.observe(termEl)
    connect()
  })

  onDestroy(() => {
    offs.forEach((f) => f())
    ro?.disconnect()
    term?.dispose()
  })

  $effect(() => {
    if (active) setTimeout(() => {
      fitNow()
      term?.focus()
    })
  })

  let fitPending = false
  function fitNow() {
    if (fitPending) return
    fitPending = true
    requestAnimationFrame(() => {
      fitPending = false
      if (termEl?.offsetParent !== null && termEl.clientWidth > 0) {
        try { fit.fit() } catch {}
      }
    })
  }

  function scheduleRefresh(side: 'local' | 'remote') {
    clearTimeout(refreshTimer[side])
    refreshTimer[side] = setTimeout(() => (side === 'local' ? localPane : remotePane)?.refresh(), 300) as unknown as number
  }

  async function paste() {
    const t = await ClipboardGetText()
    if (t) term.paste(t)
  }

  let busy = false
  let attempts = 0
  async function connect() {
    if (busy) return
    busy = true
    const again = attempts++ > 0
    tab.status = 'connecting'
    tab.error = ''
    term.write(`\x1b[90m${again ? '\r\n' : ''}Connecting to ${tab.title}…\x1b[0m\r\n`)
    try {
      fit.fit()
      const info = tab.sessionId
        ? await App.Connect(tab.id, tab.sessionId, term.cols, term.rows)
        : await App.QuickConnect(tab.id, tab.quick, term.cols, term.rows)
      tab.info = info
      tab.title = info.title
      tab.status = 'connected'
      startLsColors()
      if (!localPath) localPath = info.localDir
      if (!remotePath) remotePath = info.remoteHome
      else setTimeout(() => remotePane?.refresh())
      if (info.sftpError) toast(info.sftpError)
      for (const f of info.forwards ?? []) if (!f.active) toast(`Port forward ${f.rule} failed: ${f.error}`)
      term.focus()
    } catch (e) {
      if (!ui.tabs.some((t) => t.id === tab.id)) return // tab was closed
      tab.status = 'error'
      tab.error = String(e)
      term.write(`\x1b[31m${String(e).replace(/\n/g, '\r\n')}\x1b[0m\r\n\x1b[90mPress Enter or click Reconnect to try again.\x1b[0m\r\n`)
    } finally {
      busy = false
    }
  }

  async function upload(paths: string[], dir?: string) {
    if (!sftp) return toast('Not connected')
    try {
      await App.Upload(tab.id, paths, dir || remotePath)
    } catch (e) {
      toast(e)
    }
  }

  async function download(paths: string[], dir?: string) {
    if (!sftp) return toast('Not connected')
    if (!localPath) return toast('Choose a local folder first')
    try {
      await App.Download(tab.id, paths, dir || localPath)
    } catch (e) {
      toast(e)
    }
  }

  // Draggable splitter between terminal and file panes.
  function startSplit(e: PointerEvent) {
    const r = bodyEl.getBoundingClientRect()
    const move = (ev: PointerEvent) => {
      split = Math.max(15, Math.min(85, ((ev.clientY - r.top) / r.height) * 100))
    }
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      fitNow()
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    e.preventDefault()
  }

  // Settings changed (dialog or Ctrl+wheel): apply to this terminal.
  $effect(() => {
    const s = ui.settings
    const opts = {
      fontSize: s.fontSize,
      fontFamily: s.fontFamily || defaultFont,
      cursorBlink: s.cursorBlink,
      scrollback: s.scrollback,
      theme: themeOf(s.theme, s.colors),
    }
    if (!term) return
    for (const [k, v] of Object.entries(opts)) {
      if (JSON.stringify((term.options as Record<string, unknown>)[k]) !== JSON.stringify(v)) (term.options as Record<string, unknown>)[k] = v
    }
    fitNow()
  })
  const termBg = $derived(themeOf(ui.settings.theme, ui.settings.colors).background)

  function searchOpts(incremental = false): ISearchOptions {
    return { caseSensitive, incremental, decorations }
  }
  function findNext(incremental = false) {
    if (!searchText) {
      search.clearDecorations()
      results = null
      return
    }
    search.findNext(searchText, searchOpts(incremental))
  }
  function findPrev() {
    if (searchText) search.findPrevious(searchText, searchOpts())
  }
  async function openSearch() {
    const sel = term.hasSelection() ? term.getSelection() : ''
    if (sel && !sel.includes('\n') && sel.length < 200) searchText = sel
    searchOpen = true
    await tick()
    searchInput?.focus()
    searchInput?.select()
    if (searchText) findNext()
  }
  function closeSearch() {
    searchOpen = false
    results = null
    search.clearDecorations()
    term.clearSelection()
    term.focus()
  }
  function searchKey(e: KeyboardEvent) {
    if (e.key === 'Enter' || e.key === 'F3') {
      e.preventDefault()
      e.shiftKey ? findPrev() : findNext()
    } else if (e.key === 'Escape') {
      e.preventDefault()
      closeSearch()
    } else if (e.ctrlKey && e.shiftKey && e.code === 'KeyF') {
      e.preventDefault()
      searchInput?.select()
    }
  }
  function toggleCase() {
    caseSensitive = !caseSensitive
    search.clearDecorations()
    findNext()
  }
  const resultText = $derived(
    !results || !searchText ? '' : results.resultCount === 0 ? 'No results' : results.resultIndex < 0 ? `${results.resultCount}+ matches` : `${results.resultIndex + 1} of ${results.resultCount}`,
  )

  // Keyboard input goes out one write at a time: on Windows every call to Go runs on its
  // own goroutine, so two quick TermWrite calls could otherwise reach the server swapped.
  let pending = ''
  let writing = false
  function send(d: string) {
    pending += d
    if (!writing) flushInput()
  }
  async function flushInput() {
    writing = true
    while (pending) {
      const d = pending
      pending = ''
      try {
        await App.TermWrite(tab.id, d)
      } catch {
        // not connected any more
      }
    }
    writing = false
  }

  // Colour ls output (Settings → "Colour file names in ls"). Once per login, when the shell
  // first shows a "$ ", "# " or "% " prompt, quietly define `alias ls='ls --color=auto'`
  // for bash/zsh, unless ls is already an alias or this ls has no --color option. The
  // echoed command is hidden; the new prompt replaces the old one on the same line.
  const LS_COLOR_CMD =
    ` [ -n "$BASH_VERSION$ZSH_VERSION" ] && ! alias ls >/dev/null 2>&1 && ls --color=auto -d / >/dev/null 2>&1 && alias ls='ls --color=auto'\r`
  let lsStep: 'waiting' | 'hiding' | 'done' = 'done'
  let lsQuiet = 0
  let lsGiveUp = 0
  let hidden: Uint8Array[] = []

  function startLsColors() {
    clearTimeout(lsQuiet)
    clearTimeout(lsGiveUp)
    lsStep = ui.settings.colorLs ? 'waiting' : 'done'
    if (lsStep === 'waiting') lsGiveUp = setTimeout(() => lsStep === 'waiting' && (lsStep = 'done'), 15000) as unknown as number
  }

  function output(b: Uint8Array) {
    if (lsStep === 'hiding') return hideEcho(b)
    term.write(b)
    if (lsStep === 'waiting') {
      clearTimeout(lsQuiet)
      lsQuiet = setTimeout(checkPrompt, 400) as unknown as number // the login banner has finished
    }
  }

  function checkPrompt() {
    if (lsStep !== 'waiting' || tab.status !== 'connected') return
    const buf = term.buffer.active
    const before = buf.getLine(buf.baseY + buf.cursorY)?.translateToString(false, 0, buf.cursorX) ?? ''
    if (!/[$#%] $/.test(before)) return // not a Unix shell prompt (yet): wait for more output
    lsStep = 'hiding'
    hidden = []
    clearTimeout(lsGiveUp)
    lsGiveUp = setTimeout(() => lsStep === 'hiding' && showHidden(), 3000) as unknown as number
    send(LS_COLOR_CMD)
  }

  // Drop the echo of the command (everything up to its newline), clear the old prompt line,
  // and show the rest (the new prompt) in its place.
  function hideEcho(b: Uint8Array) {
    const nl = b.indexOf(10)
    if (nl < 0) {
      hidden.push(b)
      return
    }
    lsStep = 'done'
    hidden = []
    clearTimeout(lsGiveUp)
    term.write('\r\x1b[K')
    term.write(b.subarray(nl + 1))
  }
  function showHidden() {
    lsStep = 'done'
    for (const h of hidden) term.write(h)
    hidden = []
  }

  // Saved commands: paste the text (bracketed when the shell asks for it) and,
  // if the command is set to run, press Enter — all in one write so the order is kept.
  function sendSnippet(sn: store.Snippet) {
    snipOpen = false
    if (tab.status !== 'connected') {
      toast('Not connected')
      term.focus()
      return
    }
    let data = sn.command.replace(/\r?\n/g, '\r')
    if (term.modes.bracketedPasteMode) data = `\x1b[200~${data}\x1b[201~`
    if (sn.run) data += '\r'
    send(data)
    term.scrollToBottom()
    term.focus()
  }
  $effect(() => {
    if (!active) snipOpen = false
  })
  function closeSnippets() {
    snipOpen = false
    term.focus()
  }
  function newSnippetFromSelection() {
    snipOpen = false
    const sel = term.hasSelection() ? term.getSelection().trim() : ''
    ui.snippetEdit = newSnippet(sel)
  }

  function toggleFiles() {
    showFiles = !showFiles
    fitNow()
  }

  // AI assistant panel on the right.
  async function toggleAI() {
    showAI = !showAI
    fitNow()
    await tick()
    if (showAI) aiPanel?.focus()
    else term.focus()
  }
  const aiWaiting = $derived(waitingCount(tab.id))
  const aiBusy = $derived(aiTab(tab.id).busy)
  // A step waits for approval while the panel is hidden: show the panel.
  let lastWaiting = 0
  $effect(() => {
    const n = aiWaiting
    if (n > lastWaiting && !showAI && active) {
      showAI = true
      fitNow()
    }
    lastWaiting = n
  })

  // Text for "Attach terminal": the selection, or the last 200 lines.
  function terminalText(selectionOnly: boolean): string {
    if (selectionOnly && term.hasSelection()) return term.getSelection()
    const buf = term.buffer.active
    const end = buf.baseY + buf.cursorY
    const lines: string[] = []
    for (let i = Math.max(0, end - 199); i <= end; i++) {
      const l = buf.getLine(i)
      if (!l) continue
      if (l.isWrapped && lines.length) lines[lines.length - 1] += l.translateToString(true)
      else lines.push(l.translateToString(true))
    }
    while (lines.length && !lines[0].trim()) lines.shift()
    return lines.join('\n').trimEnd()
  }

  function startAISplit(e: PointerEvent) {
    const r = mainEl.getBoundingClientRect()
    const move = (ev: PointerEvent) => {
      aiWidth = Math.max(300, Math.min(r.width - 200, r.right - ev.clientX))
      fitNow()
    }
    const up = () => {
      window.removeEventListener('pointermove', move)
      window.removeEventListener('pointerup', up)
      localStorage.setItem('cirssh.aiWidth', String(Math.round(aiWidth)))
      fitNow()
    }
    window.addEventListener('pointermove', move)
    window.addEventListener('pointerup', up)
    e.preventDefault()
  }
  function panelKey(e: KeyboardEvent) {
    if (e.ctrlKey && e.shiftKey && e.code === 'KeyA') {
      e.preventDefault()
      toggleAI()
    } else if (e.key === 'Escape' && !e.defaultPrevented) {
      term.focus()
    }
  }
</script>

<div class="tabview" class:hidden={!active}>
  <div class="toolbar">
    <span class="status {tab.status}"></span>
    <span class="title">{tab.title}</span>
    {#if tab.status === 'connecting'}<span class="muted">connecting…</span>{/if}
    {#if tab.info?.forwards?.length}
      <span class="fwds">
        {#each tab.info.forwards as f}<span class="fw" class:bad={!f.active} title={f.error || 'active'}><Icon name="plug" size={12} />{f.rule}</span>{/each}
      </span>
    {/if}
    <span class="spacer"></span>
    {#if tab.status === 'closed' || tab.status === 'error'}
      <button onclick={connect}><Icon name="refresh" size={14} />Reconnect</button>
    {:else if tab.status === 'connecting'}
      <button onclick={() => App.Disconnect(tab.id)}>Cancel</button>
    {/if}
    <span class="snip-wrap">
      <button class="snip-btn" class:on={snipOpen} onclick={() => (snipOpen = !snipOpen)} title="Saved commands (Ctrl+Shift+Space)"><Icon name="command" size={14} />Commands</button>
      {#if snipOpen}
        <SnippetMenu sessionId={tab.sessionId} onSend={sendSnippet} onClose={closeSnippets} onNew={newSnippetFromSelection} />
      {/if}
    </span>
    <button class="icon-btn find-btn" class:on={searchOpen} onclick={() => (searchOpen ? closeSearch() : openSearch())} title="Find in terminal (Ctrl+Shift+F)"><Icon name="search" size={15} /></button>
    <button class="ai-btn" class:on={showAI} onclick={toggleAI} title="{showAI ? 'Hide' : 'Show'} AI assistant (Ctrl+Shift+A)">
      <Icon name="sparkle" size={14} />AI
      {#if aiWaiting > 0}<span class="badge warn" title="{aiWaiting} step(s) wait for your approval">{aiWaiting}</span>
      {:else if aiBusy}<span class="busy" title="The AI is working"></span>{/if}
    </button>
    <button class="files-btn" class:on={showFiles} onclick={toggleFiles} title="{showFiles ? 'Hide' : 'Show'} file transfer (Ctrl+Shift+E)">
      <Icon name="files" size={14} />Files
      {#if !showFiles && activeJobs > 0}<span class="badge" title="{activeJobs} transfer(s) in progress">{activeJobs}</span>{/if}
    </button>
  </div>

  <div class="main" bind:this={mainEl}>
  <div class="body" bind:this={bodyEl}>
    <div
      class="term"
      style="flex:{showFiles ? `0 1 ${split}%` : '1 1 100%'}; --wails-drop-target: drop; --term-bg: {termBg}"
      data-drop-tab={tab.id}
      data-drop-dir={remotePath}
      role="presentation"
      oncontextmenu={(e) => { e.preventDefault(); if (term.hasSelection()) { ClipboardSetText(term.getSelection()); term.clearSelection() } else paste() }}
    >
      <div class="xterm-host" bind:this={termEl}></div>
      {#if searchOpen}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="search" oncontextmenu={(e) => e.stopPropagation()}>
          <input bind:this={searchInput} type="text" bind:value={searchText} oninput={() => findNext(true)} onkeydown={searchKey} placeholder="Find in terminal" spellcheck="false" />
          <span class="count" class:none={resultText === 'No results'}>{resultText}</span>
          <button class="icon-btn case" class:on={caseSensitive} title="Match case" onclick={toggleCase}>Aa</button>
          <button class="icon-btn" title="Previous (Shift+Enter)" disabled={!searchText} onclick={findPrev}><Icon name="up" size={14} /></button>
          <button class="icon-btn" title="Next (Enter)" disabled={!searchText} onclick={() => findNext()}><Icon name="down" size={14} /></button>
          <button class="icon-btn" title="Close (Esc)" onclick={closeSearch}><Icon name="x" size={14} /></button>
        </div>
      {/if}
    </div>

    {#if showFiles}
      <div class="splitter" role="separator" aria-orientation="horizontal" onpointerdown={startSplit}></div>
      <div class="files">
        <div class="panes">
          <FilePane bind:this={localPane} kind="local" bind:path={localPath} disabled={!localPath} onTransfer={(p, d) => upload(p, d)} />
          <FilePane bind:this={remotePane} kind="remote" tabId={tab.id} bind:path={remotePath} disabled={!sftp} onTransfer={(p, d) => download(p, d)} />
        </div>
        <TransferList tabId={tab.id} />
      </div>
    {/if}
  </div>
  {#if showAI}
    <div class="vsplit" role="separator" aria-orientation="vertical" onpointerdown={startAISplit}></div>
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="ai" style="width:{aiWidth}px" onkeydown={panelKey}>
      <AIPanel bind:this={aiPanel} {tab} getTerminalText={terminalText} hasSelection={() => !!term?.hasSelection()} onClose={toggleAI} />
    </div>
  {/if}
  </div>
</div>

<style>
  .tabview { position: absolute; inset: 0; display: flex; flex-direction: column; }
  .tabview.hidden { visibility: hidden; pointer-events: none; }
  .toolbar { display: flex; align-items: center; gap: 8px; padding: 5px 10px; border-bottom: 1px solid var(--line); background: var(--bg2); min-height: 36px; }
  .toolbar button { padding: 3px 10px; }
  .toolbar button.on { border-color: var(--accent2); }
  .files-btn { position: relative; }
  .snip-wrap { position: relative; display: inline-flex; }
  .badge { min-width: 16px; height: 16px; padding: 0 4px; border-radius: 8px; background: var(--accent2); color: #fff; font-size: 10px; font-weight: 700; line-height: 16px; text-align: center; margin-left: 4px; }
  .status { width: 8px; height: 8px; border-radius: 50%; background: var(--muted); flex: none; }
  .status.connected { background: var(--ok); }
  .status.connecting { background: var(--warn); }
  .status.error, .status.closed { background: var(--err); }
  .title { font-weight: 600; white-space: nowrap; }
  .muted { color: var(--muted); }
  .spacer { flex: 1; }
  .fwds { display: flex; gap: 6px; overflow: hidden; }
  .fw { display: inline-flex; gap: 4px; align-items: center; font-size: 11px; color: var(--ok); background: var(--bg); border-radius: 10px; padding: 1px 8px; white-space: nowrap; }
  .fw.bad { color: var(--err); }
  .main { flex: 1; display: flex; min-height: 0; }
  .body { flex: 1; display: flex; flex-direction: column; min-height: 0; min-width: 0; }
  .vsplit { width: 5px; cursor: col-resize; background: var(--bg2); border-left: 1px solid var(--line); border-right: 1px solid var(--line); flex: none; }
  .vsplit:hover { background: var(--accent2); }
  .ai { flex: none; min-width: 0; max-width: 75%; }
  .ai-btn { position: relative; }
  .badge.warn { background: var(--warn); color: #1b1b1b; }
  .busy { width: 8px; height: 8px; border-radius: 50%; background: var(--accent); margin-left: 4px; animation: pulse 1s infinite alternate; }
  @keyframes pulse { from { opacity: 0.3 } to { opacity: 1 } }
  .term { background: var(--term-bg, #101216); min-height: 60px; padding: 4px 0 0 6px; overflow: hidden; display: flex; position: relative; }
  .search { position: absolute; top: 6px; right: 18px; z-index: 5; display: flex; align-items: center; gap: 2px; padding: 4px 6px; background: var(--bg2); border: 1px solid var(--line); border-radius: 6px; box-shadow: 0 6px 20px #0007; }
  .search input { width: 220px; padding: 3px 8px; }
  .search .count { min-width: 74px; padding: 0 6px; font-size: 12px; color: var(--muted); white-space: nowrap; text-align: center; }
  .search .count.none { color: var(--err); }
  .search .case { font-size: 12px; font-weight: 700; width: 26px; }
  .search .icon-btn.on, .find-btn.on { color: var(--accent); background: var(--bg4); }
  .xterm-host { flex: 1; min-width: 0; }
  .splitter { height: 5px; cursor: row-resize; background: var(--bg2); border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); flex: none; }
  .splitter:hover { background: var(--accent2); }
  .files { flex: 1; min-height: 80px; display: flex; flex-direction: column; background: var(--bg2); }
  .panes { flex: 1; min-height: 0; display: flex; gap: 6px; padding: 6px; }
  :global(.xterm) { height: 100%; }
  :global(.xterm .xterm-viewport) { background-color: var(--term-bg, #101216) !important; }
  :global(.xterm-viewport) { scrollbar-width: thin; }
</style>
