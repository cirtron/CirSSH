<script lang="ts">
  import { onMount } from 'svelte'
  import { ai } from '../../wailsjs/go/models'
  import { SaveAIConfig, TestAIProvider, ListAIModels } from '../../wailsjs/go/main/App'
  import { ui } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  const DEFAULT_CLAUDE = 'claude-opus-5-5'
  const CC_MODELS = ['opus', 'sonnet', 'fable', 'haiku'] // Claude Code aliases
  const kindLabel: Record<string, string> = { claude: 'Claude API', 'claude-code': 'Claude Code (subscription)', openai: 'OpenAI-compatible' }
  const copy = (c: ai.Config) => ({ ...c, providers: (c.providers ?? []).map((p) => ({ ...p })) }) as ai.Config

  let cfg = $state(copy(ui.aiConfig))
  // Keys typed here, by provider id ("-" removes the saved key). Never read back from Go.
  let keys: Record<string, string> = $state({})
  let sel = $state(cfg.providers[0]?.id ?? '')
  let models: Record<string, string[]> = $state({})
  let testing = $state(false)
  let loading = $state(false)
  let result: { ok: boolean; text: string } | null = $state(null)
  let rootEl: HTMLElement
  let seq = 0

  const cur = $derived(cfg.providers.find((p) => p.id === sel))
  const loaded = $derived(cur && cur.kind !== 'claude-code' ? (models[cur.id] ?? []) : [])

  onMount(() => {
    if (ui.settingsSection === 'ai') {
      rootEl.scrollIntoView({ block: 'start' })
      ui.settingsSection = ''
    }
  })

  function add(kind: string) {
    const id = `new${Date.now().toString(36)}${seq++}`
    const p = {
      id, kind, hasKey: false, program: '',
      name: kind === 'claude' ? 'Claude' : kind === 'claude-code' ? 'Claude Code' : 'Ollama',
      baseUrl: kind === 'openai' ? 'http://localhost:11434/v1' : '',
      model: kind === 'claude' ? DEFAULT_CLAUDE : '',
    } as ai.ProviderConfig
    cfg.providers.push(p)
    if (!cfg.default) cfg.default = id
    sel = id
    result = null
  }

  function remove(id: string) {
    cfg.providers = cfg.providers.filter((p) => p.id !== id)
    delete keys[id]
    if (cfg.default === id) cfg.default = cfg.providers[0]?.id ?? ''
    if (sel === id) sel = cfg.providers[0]?.id ?? ''
    result = null
  }

  function select(id: string) {
    sel = id
    result = null
  }

  function typedKey(p: ai.ProviderConfig) {
    const k = keys[p.id] ?? ''
    return k === '-' ? '' : k
  }

  async function test() {
    if (!cur) return
    testing = true
    result = null
    try {
      const reply = await TestAIProvider({ ...cur } as ai.ProviderConfig, typedKey(cur))
      result = { ok: true, text: reply || '(empty reply)' }
    } catch (e) {
      result = { ok: false, text: String(e) }
    } finally {
      testing = false
    }
  }

  async function loadModels() {
    if (!cur) return
    loading = true
    result = null
    try {
      const list = (await ListAIModels({ ...cur } as ai.ProviderConfig, typedKey(cur))) ?? []
      models[cur.id] = list
      if (!list.length) {
        result = { ok: false, text: 'The server has no models yet. On the Ollama server run e.g. "ollama pull qwen3.8", then click Load models again.' }
      } else {
        const names = list.slice(0, 12).join(', ') + (list.length > 12 ? ', …' : '')
        result = { ok: true, text: `${list.length} model${list.length === 1 ? '' : 's'} on this server: ${names}. Choose one in the list above.` }
        if (!cur.model) cur.model = list[0]
      }
    } catch (e) {
      result = { ok: false, text: String(e) }
    } finally {
      loading = false
    }
  }

  // Called by the Settings dialog's Save.
  export async function save() {
    const send: Record<string, string> = {}
    for (const [id, k] of Object.entries(keys)) if (k.trim()) send[id] = k.trim()
    const c = copy(cfg)
    c.timeoutSec = Math.max(5, Math.min(600, Number(c.timeoutSec) || 120))
    ui.aiConfig = await SaveAIConfig(c, send)
  }

  function kindChanged(p: ai.ProviderConfig) {
    if (p.kind === 'claude' && !p.model) p.model = DEFAULT_CLAUDE
    if (p.kind === 'claude-code' && p.model === DEFAULT_CLAUDE) p.model = ''
    result = null
  }

  function isCloud(p: ai.ProviderConfig) {
    return p.kind !== 'openai' || !/^https?:\/\/(localhost|127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|[^/]*\.local\b)/.test(p.baseUrl)
  }
</script>

<h3 bind:this={rootEl}>AI assistant</h3>
<div class="providers">
  <div class="list">
    {#each cfg.providers as p (p.id)}
      <button type="button" class="prov" class:on={p.id === sel} onclick={() => select(p.id)}>
        <span class="pn">{p.name || p.model || 'Unnamed'}{#if p.id === cfg.default}<small class="def">default</small>{/if}</span>
        <small>{kindLabel[p.kind] ?? p.kind} · {p.model || (p.kind === 'claude-code' ? 'default model' : 'no model')}</small>
      </button>
    {:else}
      <p class="muted empty">No AI server yet.</p>
    {/each}
    <div class="adds">
      <button type="button" class="small" onclick={() => add('claude-code')} title="Use the Claude Code installed on this PC, logged in with your Claude subscription. No API key."><Icon name="plus" size={12} />Claude Code (訂閱)</button>
      <button type="button" class="small" onclick={() => add('claude')} title="Claude through the Anthropic API, with an API key"><Icon name="plus" size={12} />Claude API</button>
      <button type="button" class="small" onclick={() => add('openai')} title="Ollama, LM Studio, vLLM, OpenAI, DeepSeek and other servers with an OpenAI-compatible API"><Icon name="plus" size={12} />OpenAI-compatible</button>
    </div>
  </div>

  {#if cur}
    <div class="grid edit">
      <label for="ai-name">Name</label>
      <input id="ai-name" type="text" bind:value={cur.name} spellcheck="false" />
      <label for="ai-kind">Type</label>
      <select id="ai-kind" bind:value={cur.kind} onchange={() => kindChanged(cur)}>
        <option value="claude-code">Claude Code (subscription, no API key)</option>
        <option value="claude">Claude (Anthropic API key)</option>
        <option value="openai">OpenAI-compatible (Ollama, vLLM, OpenAI…)</option>
      </select>
      {#if cur.kind === 'claude-code'}
        <label for="ai-prog">Program</label>
        <input id="ai-prog" type="text" bind:value={cur.program} spellcheck="false" placeholder="found automatically (claude.exe)" />
      {:else}
        <label for="ai-url">Server URL</label>
        <input id="ai-url" type="text" bind:value={cur.baseUrl} spellcheck="false"
          placeholder={cur.kind === 'claude' ? 'https://api.anthropic.com (leave empty)' : 'http://ollama-host:11434/v1'} />
      {/if}
      <label for="ai-model">Model</label>
      <div class="row">
        <input id="ai-model" type="text" bind:value={cur.model} list="ai-models-{cur.id}" spellcheck="false" style="flex:1"
          placeholder={cur.kind === 'claude' ? DEFAULT_CLAUDE : cur.kind === 'claude-code' ? "Claude Code's default" : 'e.g. qwen3:32b'} />
        <datalist id="ai-models-{cur.id}">{#if cur.kind === 'claude-code'}{#each CC_MODELS as m}<option value={m}></option>{/each}{/if}</datalist>
        {#if cur.kind !== 'claude-code'}<button type="button" onclick={loadModels} disabled={loading}>{loading ? 'Loading…' : 'Load models'}</button>{/if}
      </div>
      {#if loaded.length}
        <span></span>
        <select class="pick" value={loaded.includes(cur.model) ? cur.model : ''} onchange={(e) => (cur.model = e.currentTarget.value)} title="Models installed on this server">
          <option value="" disabled>Choose one of the {loaded.length} models on this server…</option>
          {#each loaded as m}<option value={m}>{m}</option>{/each}
        </select>
      {/if}
      {#if cur.kind === 'claude-code'}
        <span></span>
        <p class="hint">Uses the Claude Code installed on this PC and its login (install it from claude.com/claude-code, then run <code>claude</code> once to log in). Requests count against your Claude subscription's limits. Claude Code's own tools are switched off: it can only act through CirSSH's approval cards. CirSSH never sees your Claude password or token.</p>
      {:else}
      <label for="ai-key">API key</label>
      <div class="row">
        <input id="ai-key" type="password" autocomplete="off" style="flex:1"
          value={typedKey(cur)} oninput={(e) => (keys[cur.id] = e.currentTarget.value)}
          placeholder={keys[cur.id] === '-' ? 'saved key will be removed' : cur.hasKey ? 'saved (leave empty to keep it)' : cur.kind === 'claude' ? 'sk-ant-…' : 'only if the server needs one'} />
        {#if cur.hasKey && keys[cur.id] !== '-'}
          <button type="button" class="small" onclick={() => (keys[cur.id] = '-')} title="Remove the saved key when you press Save">Remove key</button>
        {/if}
      </div>
      {/if}
      <span></span>
      <div class="row">
        <button type="button" onclick={test} disabled={testing}>{testing ? 'Testing…' : 'Test'}</button>
        {#if cur.id !== cfg.default}<button type="button" class="small" onclick={() => (cfg.default = cur.id)}>Make default</button>{/if}
        <span class="spacer"></span>
        <button type="button" class="small danger" onclick={() => remove(cur.id)}><Icon name="trash" size={12} />Delete</button>
      </div>
      {#if result}
        <span></span>
        <div class="result" class:bad={!result.ok}>{result.text}</div>
      {/if}
      {#if isCloud(cur)}
        <span></span>
        <p class="hint">Command output, files the AI reads and terminal text you attach are sent to this server{cur.kind !== 'openai' ? ' (Anthropic)' : ''}. Your passwords, keys and sudo password are not.</p>
      {/if}
    </div>
  {/if}
</div>

<div class="grid">
  <span></span>
  <label class="check" title="Commands that only look (ls, cat, systemctl status, journalctl…) run without asking. Anything else always waits for your Run."><input type="checkbox" bind:checked={cfg.autoReadOnly} /> Run read-only commands without asking</label>
  <label for="ai-timeout">Timeout</label>
  <div class="row"><input id="ai-timeout" type="number" min="5" max="600" bind:value={cfg.timeoutSec} style="width:80px" /><span class="muted">seconds per command (the AI may ask for up to 600)</span></div>
  <label for="ai-mode">Run commands</label>
  <select id="ai-mode" bind:value={cfg.mode}>
    <option value="channel">On a separate channel (default; your terminal is left alone)</option>
    <option value="terminal">In the terminal (you see them; cd and sudo -i carry over)</option>
  </select>
</div>
<p class="hint">Anything that changes the server waits for your approval; a red ⚠ marks dangerous commands. Changed files are backed up next to the original as <code>name.cirssh-bak-…</code>. A sudo password is asked by CirSSH, kept for that connection only and never sent to the AI.</p>

<style>
  h3 { margin: 10px 0 2px; font-size: 12px; text-transform: uppercase; letter-spacing: 0.6px; color: var(--muted); font-weight: 600; }
  .providers { display: grid; grid-template-columns: 170px 1fr; gap: 12px; align-items: start; }
  .list { display: flex; flex-direction: column; gap: 4px; }
  .prov { display: flex; flex-direction: column; align-items: flex-start; text-align: left; padding: 5px 8px; gap: 1px; min-width: 0; }
  .prov.on { border-color: var(--accent2); background: var(--bg4); }
  .prov small { color: var(--muted); font-size: 10px; max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .pn { display: flex; gap: 6px; align-items: center; max-width: 100%; overflow: hidden; }
  .def { font-size: 9px; color: var(--accent); border: 1px solid var(--accent2); border-radius: 6px; padding: 0 4px; }
  .adds { display: flex; flex-direction: column; gap: 4px; margin-top: 4px; }
  .empty { margin: 4px 0; }
  .grid { display: grid; grid-template-columns: 110px 1fr; gap: 10px 12px; align-items: center; }
  .grid.edit { grid-template-columns: 84px 1fr; }
  .grid > label { color: var(--muted); }
  .grid > label.check { color: var(--text); display: flex; gap: 8px; align-items: center; }
  .row { display: flex; gap: 8px; align-items: center; min-width: 0; }
  .spacer { flex: 1; }
  .muted { color: var(--muted); font-size: 12px; }
  .hint { color: var(--muted); margin: 0; line-height: 1.5; font-size: 12px; }
  .small { padding: 2px 8px; font-size: 12px; display: inline-flex; gap: 4px; align-items: center; }
  .danger { color: var(--err); }
  .result { font-size: 12px; color: var(--ok); white-space: pre-wrap; max-height: 90px; overflow: auto; overflow-wrap: anywhere; }
  .result.bad { color: var(--err); }
  code { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 11px; background: var(--bg); padding: 1px 4px; border-radius: 3px; }
</style>
