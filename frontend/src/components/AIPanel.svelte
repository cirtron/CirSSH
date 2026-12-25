<script lang="ts">
  import { tick } from 'svelte'
  import * as App from '../../wailsjs/go/main/App'
  import type { ai } from '../../wailsjs/go/models'
  import { ui, toast, type Tab } from '../lib/state.svelte'
  import { aiTab, shortTokens, type AIStep } from '../lib/ai.svelte'
  import { renderMarkdown } from '../lib/markdown'
  import Icon from './Icon.svelte'

  let {
    tab,
    getTerminalText,
    hasSelection,
    onClose,
  }: { tab: Tab; getTerminalText: (selectionOnly: boolean) => string; hasSelection: () => boolean; onClose: () => void } = $props()

  const st = $derived(aiTab(tab.id))
  const connected = $derived(tab.status === 'connected')
  let text = $state('')
  let attach = $state(false)
  let sending = $state(false)
  let listEl: HTMLDivElement | undefined = $state()
  let inputEl: HTMLTextAreaElement | undefined = $state()
  // svelte-ignore state_referenced_locally
  let provider = $state(ui.aiConfig.default)
  // Edits to waiting steps, by step id.
  let edits: Record<string, { command: string; content: string; note: string; editContent: boolean }> = $state({})

  const providers = $derived(ui.aiConfig.providers ?? [])
  const current = $derived(providers.find((p) => p.id === provider) ?? providers[0])
  const cloud = $derived(
    !!current && (current.kind !== 'openai' || !/^https?:\/\/(localhost|127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|[^/]*\.local\b)/.test(current.baseUrl)),
  )

  $effect(() => {
    if (!providers.some((p) => p.id === provider)) provider = ui.aiConfig.default
  })

  // Sync mode/busy from Go when the panel opens or the tab (re)connects.
  $effect(() => {
    if (!connected) return
    App.AIGetState(tab.id)
      .then((s) => {
        st.mode = s.mode
        st.busy = s.busy
      })
      .catch(() => {})
  })

  // Keep the newest message in view while near the bottom.
  let stick = true
  $effect(() => {
    void st.items.length
    void (st.items.at(-1) as { text?: string } | undefined)?.text
    if (stick) tick().then(() => listEl?.scrollTo({ top: listEl.scrollHeight }))
  })
  function onScroll() {
    if (listEl) stick = listEl.scrollHeight - listEl.scrollTop - listEl.clientHeight < 60
  }

  export function focus() {
    inputEl?.focus()
  }

  async function send() {
    const msg = text.trim()
    if (!msg || sending) return
    if (!connected) return toast('Not connected')
    if (!current) return toast('Add an AI server first: Settings → AI assistant')
    if (st.busy) return
    const att = attach ? getTerminalText(hasSelection()) : ''
    sending = true
    try {
      await App.AIAsk(tab.id, current.id, msg, att)
      st.items.push({ kind: 'user', text: msg, attached: att ? att.split('\n').length : 0 })
      text = ''
      attach = false
      stick = true
    } catch (e) {
      toast(e)
    } finally {
      sending = false
    }
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Enter' && !e.shiftKey && !e.isComposing) {
      e.preventDefault()
      send()
    }
  }

  async function setMode(m: string) {
    try {
      await App.AISetMode(tab.id, m)
      st.mode = m
    } catch (e) {
      toast(e)
    }
  }

  function reset() {
    App.AIReset(tab.id)
    st.items = []
    st.usage = { input: 0, output: 0, cached: 0 }
  }

  // Editable copies of steps that wait for an answer (made here, not while rendering).
  $effect(() => {
    for (const it of st.items) {
      if (it.kind === 'step' && it.step.status === 'waiting' && !edits[it.step.id]) {
        edits[it.step.id] = { command: it.step.command, content: it.step.content, note: '', editContent: false }
      }
    }
  })
  function editOf(s: AIStep) {
    return edits[s.id] ?? { command: s.command, content: s.content, note: '', editContent: false }
  }

  async function answer(s: AIStep, run: boolean) {
    const e = editOf(s)
    try {
      await App.AIAnswer(tab.id, s.id, {
        run,
        command: s.tool === 'run_command' ? e.command : '',
        content: s.tool === 'write_file' && e.editContent ? e.content : '',
        note: e.note,
      } as ai.Answer)
    } catch (err) {
      toast(err)
    }
  }

  const statusText: Record<string, string> = {
    waiting: 'Waiting for you', running: 'Running…', skipped: 'Skipped', error: 'Failed', stopped: 'Stopped',
  }
  function lines(s: string) {
    return s ? s.split('\n').length : 0
  }
</script>

<div class="panel">
  <div class="head">
    <Icon name="sparkle" size={15} />
    <b>AI</b>
    {#if providers.length}
      <select bind:value={provider} title="AI server">
        {#each providers as p}<option value={p.id}>{p.name || p.model}</option>{/each}
      </select>
    {/if}
    <span class="spacer"></span>
    <div class="seg" title="Where the AI's commands run">
      <button class:on={st.mode !== 'terminal'} onclick={() => setMode('channel')} title="Each command runs on its own channel; results show here. Your terminal is not touched.">獨立通道</button>
      <button class:on={st.mode === 'terminal'} onclick={() => setMode('terminal')} title="Commands are typed into your terminal: cd, sudo -i etc. carry over. Don't type while the AI works.">在 terminal</button>
    </div>
    <button class="icon-btn" title="New conversation" onclick={reset} disabled={st.busy}><Icon name="refresh" size={14} /></button>
    <button class="icon-btn" title="Close (Ctrl+Shift+A)" onclick={onClose}><Icon name="x" size={14} /></button>
  </div>

  <div class="list" bind:this={listEl} onscroll={onScroll}>
    {#if !st.items.length}
      <div class="intro">
        {#if !providers.length}
          <p><b>Set up an AI server first.</b></p>
          <p>Open <button class="link" onclick={() => { ui.settingsSection = 'ai'; ui.showSettings = true }}>Settings → AI assistant</button> and add Claude (API key) or an OpenAI-compatible server such as Ollama.</p>
        {:else}
          <p>Describe what to set up or what is wrong on this server, e.g.</p>
          <ul>
            <li>“nginx returns 502, find out why”</li>
            <li>“the disk is almost full, what is using it?”</li>
            <li>“set up a daily backup of /var/www”</li>
          </ul>
          <p class="muted">Read-only commands run by themselves; anything that changes the server waits for your <b>Run</b>. Tick <i>Attach terminal</i> to show the AI an error from your terminal.</p>
        {/if}
      </div>
    {/if}

    {#each st.items as it, i (i)}
      {#if it.kind === 'user'}
        <div class="msg user">
          {it.text}
          {#if it.attached}<div class="att"><Icon name="terminal" size={11} /> {it.attached} terminal lines attached</div>{/if}
        </div>
      {:else if it.kind === 'ai'}
        <div class="msg ai">{@html renderMarkdown(it.text)}</div>
      {:else if it.kind === 'note'}
        <div class="note">{it.text}</div>
      {:else if it.kind === 'error'}
        <div class="err">{it.text}</div>
      {:else}
        {@const s = it.step}
        {@const e = s.status === 'waiting' ? edits[s.id] : null}
        <div class="step {s.status}" class:danger={!!s.danger}>
          {#if s.tool === 'continue'}
            <div class="why">{s.why}</div>
            {#if s.status === 'waiting'}
              <div class="btns"><button class="primary" onclick={() => answer(s, true)}>Continue</button><button onclick={() => answer(s, false)}>Stop here</button></div>
            {/if}
          {:else}
            <div class="top">
              <Icon name={s.tool === 'run_command' ? 'terminal' : s.tool === 'read_file' ? 'file' : 'edit'} size={13} />
              <span class="tool">{s.tool === 'run_command' ? 'Command' : s.tool === 'read_file' ? 'Read file' : 'Change file'}</span>
              {#if s.danger}<span class="badge red" title={s.danger}>⚠ dangerous</span>
              {:else if s.auto}<span class="badge grey">auto · read-only</span>
              {:else}<span class="badge amber">needs approval</span>{/if}
              {#if s.tool === 'run_command' && s.mode === 'terminal'}<span class="badge grey">terminal</span>{/if}
              <span class="spacer"></span>
              {#if s.status === 'done'}
                <span class="st" class:bad={s.exit !== 0 && s.exit !== -1}>{s.exit === 0 ? '✓' : s.exit === -1 ? '…' : `exit ${s.exit}`}{s.ms ? ` · ${(s.ms / 1000).toFixed(1)} s` : ''}</span>
              {:else}
                <span class="st {s.status}">{statusText[s.status] ?? s.status}</span>
              {/if}
            </div>
            {#if s.reason}<div class="reason">{s.reason}</div>{/if}
            {#if s.danger}<div class="dangertext">⚠ {s.danger}. Check carefully before running.</div>{/if}

            {#if s.tool === 'run_command'}
              {#if e}
                <textarea class="cmd" rows={Math.min(8, lines(e.command) + 1)} bind:value={e.command} spellcheck="false"></textarea>
              {:else}
                <pre class="cmd">{s.command}</pre>
              {/if}
            {:else}
              <div class="path">{s.path}</div>
              {#if s.tool === 'write_file'}
                {#if e?.editContent}
                  <textarea class="cmd" rows="12" bind:value={e.content} spellcheck="false"></textarea>
                {:else if s.diff}
                  <pre class="diff">{#each s.diff.split('\n') as l}<span class={l[0] === '+' ? 'add' : l[0] === '-' ? 'del' : ''}>{l}
</span>{/each}</pre>
                {/if}
              {/if}
            {/if}

            {#if e}
              {#if s.why}<div class="why">Needs your approval: {s.why}.</div>{/if}
              <input class="noteinput" type="text" placeholder="Note to the AI (optional, e.g. why you skip it)" bind:value={e.note} />
              <div class="btns">
                <button class={s.danger ? 'dangerbtn' : 'primary'} onclick={() => answer(s, true)}>{s.tool === 'write_file' ? 'Write file' : 'Run'}</button>
                <button onclick={() => answer(s, false)}>Skip</button>
                {#if s.tool === 'write_file'}
                  <button class="small" onclick={() => (e.editContent = !e.editContent)}>{e.editContent ? 'Show diff' : 'Edit content'}</button>
                {/if}
              </div>
            {/if}

            {#if s.note}<div class="snote">{s.note}</div>{/if}
            {#if s.output && s.status !== 'waiting' && s.tool !== 'write_file'}
              <details open={s.status === 'error' || (s.exit !== 0 && lines(s.output) <= 30) || lines(s.output) <= 6}>
                <summary>Output · {lines(s.output)} line{lines(s.output) === 1 ? '' : 's'}{s.truncated ? ' (cut)' : ''}</summary>
                <pre class="out">{s.output}</pre>
              </details>
            {:else if s.output && s.tool === 'write_file'}
              <div class="snote">{s.output}</div>
            {/if}
          {/if}
        </div>
      {/if}
    {/each}
    {#if st.busy && !st.items.some((x) => x.kind === 'step' && (x.step.status === 'waiting' || x.step.status === 'running'))}
      <div class="thinking"><span class="dot"></span><span class="dot"></span><span class="dot"></span></div>
    {/if}
  </div>

  <div class="input">
    <textarea
      bind:this={inputEl}
      bind:value={text}
      onkeydown={key}
      rows="3"
      placeholder={connected ? 'Ask the AI to set up or debug this server…  (Enter to send, Shift+Enter for a new line)' : 'Connect first'}
      disabled={!connected}
    ></textarea>
    <div class="row">
      <label class="chk" title="Send the last 200 lines of the terminal (or the selected text) with your message">
        <input type="checkbox" bind:checked={attach} /> Attach terminal{hasSelection() ? ' selection' : ''}
      </label>
      <span class="spacer"></span>
      {#if st.busy}
        <button class="dangerbtn" onclick={() => App.AIStop(tab.id)}><Icon name="x" size={12} />Stop</button>
      {/if}
      <button class="primary" onclick={send} disabled={!text.trim() || sending || st.busy || !connected}>Send</button>
    </div>
    <div class="foot">
      {#if st.usage.input || st.usage.output}<span>tokens: in {shortTokens(st.usage.input)} · out {shortTokens(st.usage.output)}{st.usage.cached ? ` · cached ${shortTokens(st.usage.cached)}` : ''}</span>{/if}
      {#if cloud && current}<span class="priv" title="Command output, file contents you let the AI read, and attached terminal text are sent to this AI server. Passwords, keys and the sudo password are not."><Icon name="key" size={10} /> output is sent to {current.name || current.kind}</span>{/if}
    </div>
  </div>
</div>

<style>
  .panel { height: 100%; display: flex; flex-direction: column; background: var(--bg2); min-width: 0; }
  .head { display: flex; align-items: center; gap: 6px; padding: 6px 8px; border-bottom: 1px solid var(--line); color: var(--text); }
  .head select { max-width: 150px; padding: 2px 6px; font-size: 12px; }
  .spacer { flex: 1; }
  .seg { display: inline-flex; border: 1px solid var(--line); border-radius: 6px; overflow: hidden; }
  .seg button { border: 0; border-radius: 0; padding: 2px 8px; font-size: 12px; background: transparent; }
  .seg button.on { background: var(--accent2); color: #fff; }
  .list { flex: 1; overflow: auto; padding: 10px; display: flex; flex-direction: column; gap: 8px; }
  .intro { color: var(--text); line-height: 1.5; font-size: 13px; }
  .intro ul { margin: 4px 0 8px 18px; padding: 0; }
  .intro p { margin: 4px 0; }
  .muted { color: var(--muted); font-size: 12px; }
  .link { border: 0; background: none; color: var(--accent); padding: 0; text-decoration: underline; cursor: pointer; }
  .msg { padding: 7px 10px; border-radius: 8px; line-height: 1.45; font-size: 13px; overflow-wrap: anywhere; }
  .msg.user { align-self: flex-end; max-width: 88%; background: var(--accent2); color: #fff; white-space: pre-wrap; }
  .att { font-size: 11px; opacity: 0.85; margin-top: 4px; display: flex; gap: 4px; align-items: center; }
  .msg.ai { background: var(--bg); border: 1px solid var(--line); }
  .msg.ai :global(p) { margin: 2px 0; }
  .msg.ai :global(ul), .msg.ai :global(ol) { margin: 2px 0 2px 18px; padding: 0; }
  .msg.ai :global(.md-h) { font-weight: 700; margin: 6px 0 2px; }
  .msg.ai :global(.md-gap) { height: 4px; }
  .msg.ai :global(code) { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 12px; background: var(--bg3, #0006); padding: 0 4px; border-radius: 3px; }
  .msg.ai :global(.md-code) { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 12px; background: #0008; padding: 6px 8px; border-radius: 5px; overflow: auto; margin: 4px 0; white-space: pre; }
  .note { text-align: center; color: var(--muted); font-size: 12px; }
  .err { color: var(--err); background: #ef5f5f18; border: 1px solid #ef5f5f55; border-radius: 6px; padding: 6px 8px; font-size: 12px; white-space: pre-wrap; }
  .step { border: 1px solid var(--line); border-radius: 8px; padding: 7px 9px; background: var(--bg); font-size: 12px; display: flex; flex-direction: column; gap: 5px; }
  .step.waiting { border-color: var(--warn); box-shadow: 0 0 0 1px #e5b04a40; }
  .step.danger.waiting { border-color: var(--err); box-shadow: 0 0 0 1px #ef5f5f50; }
  .top { display: flex; align-items: center; gap: 6px; color: var(--muted); }
  .tool { font-weight: 600; color: var(--text); }
  .badge { font-size: 10px; border-radius: 8px; padding: 0 6px; border: 1px solid; }
  .badge.grey { color: var(--muted); border-color: var(--line); }
  .badge.amber { color: var(--warn); border-color: var(--warn); }
  .badge.red { color: var(--err); border-color: var(--err); font-weight: 700; }
  .st { font-size: 11px; color: var(--ok); }
  .st.bad, .st.error, .st.stopped { color: var(--err); }
  .st.waiting { color: var(--warn); font-weight: 600; }
  .st.running { color: var(--accent); }
  .st.skipped { color: var(--muted); }
  .reason { color: var(--text); }
  .dangertext { color: var(--err); font-weight: 600; }
  .why { color: var(--muted); }
  .cmd { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 12px; margin: 0; padding: 6px 8px; background: #0007; color: #e6e9ef; border-radius: 5px; white-space: pre-wrap; word-break: break-all; border: 1px solid transparent; resize: vertical; width: 100%; box-sizing: border-box; }
  textarea.cmd { border-color: var(--line); }
  .path { font-family: 'Cascadia Mono', Consolas, monospace; color: var(--accent); word-break: break-all; }
  .diff { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 11px; margin: 0; padding: 6px 8px; background: #0007; border-radius: 5px; max-height: 260px; overflow: auto; white-space: pre; color: #cfd3da; }
  .diff .add { color: #5fdc9a; background: #1f6f4a33; }
  .diff .del { color: #ff7b7b; background: #8a2f2f33; }
  .noteinput { font-size: 12px; padding: 3px 8px; }
  .btns { display: flex; gap: 6px; }
  .btns button { padding: 3px 12px; }
  .small { font-size: 11px; }
  .dangerbtn { background: var(--err); color: #fff; border-color: var(--err); display: inline-flex; align-items: center; gap: 4px; }
  .snote { color: var(--muted); font-style: italic; }
  details summary { cursor: pointer; color: var(--muted); }
  .out { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 11px; margin: 4px 0 0; padding: 6px 8px; background: #0007; color: #d8dce4; border-radius: 5px; max-height: 300px; overflow: auto; white-space: pre-wrap; word-break: break-all; }
  .thinking { display: flex; gap: 4px; padding: 4px 8px; }
  .dot { width: 6px; height: 6px; border-radius: 50%; background: var(--muted); animation: blink 1.2s infinite; }
  .dot:nth-child(2) { animation-delay: 0.2s; }
  .dot:nth-child(3) { animation-delay: 0.4s; }
  @keyframes blink { 0%, 80%, 100% { opacity: 0.2 } 40% { opacity: 1 } }
  .input { border-top: 1px solid var(--line); padding: 8px; display: flex; flex-direction: column; gap: 6px; }
  .input textarea { resize: none; font-size: 13px; width: 100%; box-sizing: border-box; }
  .row { display: flex; align-items: center; gap: 6px; }
  .row button { padding: 3px 12px; }
  .chk { display: flex; gap: 5px; align-items: center; color: var(--muted); font-size: 12px; cursor: pointer; }
  .foot { display: flex; gap: 10px; color: var(--muted); font-size: 11px; flex-wrap: wrap; }
  .priv { margin-left: auto; display: inline-flex; gap: 4px; align-items: center; }
</style>
