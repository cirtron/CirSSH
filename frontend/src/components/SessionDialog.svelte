<script lang="ts">
  import { main, store } from '../../wailsjs/go/models'
  import { SaveSession, PickKeyFile, PickLocalFolder } from '../../wailsjs/go/main/App'
  import { ui, toast, openSession } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  let { reload }: { reload: () => Promise<void> } = $props()

  // Edit a copy; ui.editing is non-null while this dialog is shown.
  let f = $state<main.SessionForm>({ ...ui.editing!, forwards: (ui.editing!.forwards ?? []).map((x) => ({ ...x })) } as main.SessionForm)
  let section = $state<'general' | 'auth' | 'forward' | 'advanced'>('general')
  let saving = $state(false)
  const folders = $derived([...new Set(ui.sessions.map((s) => s.folder).filter(Boolean))])

  function addForward() {
    f.forwards.push({ type: 'L', bindAddr: '127.0.0.1', bindPort: 0, destHost: 'localhost', destPort: 0 } as store.Forward)
  }

  async function browseKey() {
    try {
      const p = await PickKeyFile()
      if (p) f.keyPath = p
    } catch (e) {
      toast(e)
    }
  }

  async function browseLocal() {
    const p = await PickLocalFolder(f.localDir)
    if (p) f.localDir = p
  }

  let nameEl: HTMLInputElement | undefined = $state()
  let autofocused = false
  $effect(() => {
    // New session: start typing the name straight away (once, not on every return to General).
    if (nameEl && !f.id && !autofocused) {
      autofocused = true
      nameEl.focus()
    }
  })

  async function save(connect: boolean) {
    if (!f.name?.trim()) {
      section = 'general'
      toast('Please give the session a name.')
      setTimeout(() => nameEl?.focus())
      return
    }
    saving = true
    try {
      const form = { ...f, port: Number(f.port) || 22, keepAlive: Number(f.keepAlive) || 0 } as main.SessionForm
      form.forwards = f.forwards.map((x) => ({ ...x, bindPort: Number(x.bindPort), destPort: Number(x.destPort) }) as store.Forward)
      const saved = await SaveSession(form)
      await reload()
      ui.editing = null
      if (connect) openSession(saved)
    } catch (e) {
      toast(e)
    } finally {
      saving = false
    }
  }

  function keydown(e: KeyboardEvent) {
    if (e.key === 'Escape') ui.editing = null
  }
</script>

<svelte:window onkeydown={keydown} />

<div class="backdrop">
  <form class="dlg" onsubmit={(e) => { e.preventDefault(); save(false) }}>
    <header>
      <span>{f.id ? 'Edit session' : 'New session'}</span>
      <button type="button" class="icon-btn" onclick={() => (ui.editing = null)}><Icon name="x" /></button>
    </header>

    <nav>
      <button type="button" class:on={section === 'general'} onclick={() => (section = 'general')}><Icon name="server" size={14} />General</button>
      <button type="button" class:on={section === 'auth'} onclick={() => (section = 'auth')}><Icon name="key" size={14} />Authentication</button>
      <button type="button" class:on={section === 'forward'} onclick={() => (section = 'forward')}><Icon name="plug" size={14} />Port forwarding {#if f.forwards.length}({f.forwards.length}){/if}</button>
      <button type="button" class:on={section === 'advanced'} onclick={() => (section = 'advanced')}><Icon name="files" size={14} />Advanced</button>
    </nav>

    <div class="body">
      {#if section === 'general'}
        <div class="grid">
          <label for="name">Name <span class="req">*</span></label>
          <input id="name" type="text" bind:this={nameEl} bind:value={f.name} placeholder="e.g. Web server" />
          <label for="host">Host</label>
          <div class="row">
            <input id="host" type="text" bind:value={f.host} placeholder="server.example.com or 10.0.0.5" spellcheck="false" style="flex:1" />
            <label for="port" class="inline">Port</label>
            <input id="port" type="number" min="1" max="65535" bind:value={f.port} style="width:80px" />
          </div>
          <label for="user">User</label>
          <input id="user" type="text" bind:value={f.user} placeholder="(ask when connecting)" spellcheck="false" />
          <label for="folder">Folder</label>
          <input id="folder" type="text" bind:value={f.folder} list="folders" placeholder="(none)" />
          <datalist id="folders">
            {#each folders as x}<option value={x}></option>{/each}
          </datalist>
        </div>
      {:else if section === 'auth'}
        <div class="grid">
          <label for="auth">Method</label>
          <select id="auth" bind:value={f.authType}>
            <option value="auto">Automatic (key, then password)</option>
            <option value="password">Password / keyboard-interactive</option>
            <option value="key">Private key only</option>
          </select>
          {#if f.authType !== 'key'}
            <label for="pw">Password</label>
            <input id="pw" type="password" bind:value={f.password} placeholder={f.hasPassword ? '•••••• (saved — type to replace)' : 'Leave empty to be asked'} autocomplete="off" />
          {/if}
          {#if f.authType !== 'password'}
            <label for="key">Private key</label>
            <div class="row">
              <input id="key" type="text" bind:value={f.keyPath} placeholder="OpenSSH, PEM or PuTTY .ppk file" spellcheck="false" style="flex:1" />
              <button type="button" onclick={browseKey}>Browse…</button>
            </div>
            <label for="pp">Passphrase</label>
            <input id="pp" type="password" bind:value={f.passphrase} placeholder={f.hasPassphrase ? '•••••• (saved — type to replace)' : 'Leave empty to be asked'} autocomplete="off" />
          {/if}
          {#if f.hasPassword || f.hasPassphrase}
            <span></span>
            <label class="check"><input type="checkbox" bind:checked={f.forgetSecrets} /> Forget saved password and passphrase</label>
          {/if}
        </div>
        <p class="hint"><Icon name="shield" size={14} /> Saved passwords are encrypted with Windows DPAPI and can only be read by your Windows account on this PC.</p>
      {:else if section === 'forward'}
        <p class="hint plain">
          <b>Local (L)</b>: a port on this PC reaches a host:port through the server.
          <b>Remote (R)</b>: a port on the server reaches a host:port through this PC.
        </p>
        {#if f.forwards.length}
          <table class="fw">
            <thead><tr><th>Type</th><th>Listen address</th><th>Port</th><th></th><th>Destination host</th><th>Port</th><th></th></tr></thead>
            <tbody>
              {#each f.forwards as fw, i}
                <tr>
                  <td><select bind:value={fw.type}><option value="L">L</option><option value="R">R</option></select></td>
                  <td><input type="text" bind:value={fw.bindAddr} placeholder={fw.type === 'L' ? '127.0.0.1' : 'localhost'} spellcheck="false" /></td>
                  <td><input type="number" min="1" max="65535" bind:value={fw.bindPort} style="width:80px" /></td>
                  <td class="arrow"><Icon name="right" size={14} /></td>
                  <td><input type="text" bind:value={fw.destHost} spellcheck="false" /></td>
                  <td><input type="number" min="1" max="65535" bind:value={fw.destPort} style="width:80px" /></td>
                  <td><button type="button" class="icon-btn" title="Remove" onclick={() => f.forwards.splice(i, 1)}><Icon name="trash" size={14} /></button></td>
                </tr>
              {/each}
            </tbody>
          </table>
        {/if}
        <button type="button" onclick={addForward}><Icon name="plus" size={14} />Add forward</button>
      {:else}
        <div class="grid">
          <label for="ka">Keep-alive</label>
          <div class="row"><input id="ka" type="number" min="0" bind:value={f.keepAlive} style="width:90px" /><span class="muted">seconds (0 = off)</span></div>
          <label for="rd">Remote folder</label>
          <input id="rd" type="text" bind:value={f.remoteDir} placeholder="(home folder)" spellcheck="false" />
          <label for="ld">Local folder</label>
          <div class="row">
            <input id="ld" type="text" bind:value={f.localDir} placeholder="(your user folder)" spellcheck="false" style="flex:1" />
            <button type="button" onclick={browseLocal}>Browse…</button>
          </div>
        </div>
      {/if}
    </div>

    <footer>
      <button type="button" onclick={() => (ui.editing = null)}>Cancel</button>
      <button type="submit" disabled={saving || !f.host.trim()}>Save</button>
      <button type="button" class="primary" disabled={saving || !f.host.trim()} onclick={() => save(true)}>Save &amp; connect</button>
    </footer>
  </form>
</div>

<style>
  .backdrop { position: fixed; inset: 0; background: #0009; display: grid; place-items: center; z-index: 50; }
  .dlg {
    width: min(720px, 94vw);
    max-height: 90vh;
    background: var(--bg2);
    border: 1px solid var(--line);
    border-radius: 10px;
    display: flex;
    flex-direction: column;
    box-shadow: 0 20px 60px #0008;
  }
  header { display: flex; justify-content: space-between; align-items: center; padding: 12px 14px 8px 18px; font-size: 15px; font-weight: 600; }
  nav { display: flex; gap: 4px; padding: 0 14px; border-bottom: 1px solid var(--line); }
  nav button { background: none; border: none; border-bottom: 2px solid transparent; border-radius: 0; color: var(--muted); padding: 8px 10px; }
  nav button:hover { background: none !important; color: var(--text); }
  nav button.on { color: var(--text); border-bottom-color: var(--accent); }
  .body { padding: 18px; overflow: auto; min-height: 260px; display: flex; flex-direction: column; gap: 12px; align-items: flex-start; }
  .grid { display: grid; grid-template-columns: 110px 1fr; gap: 10px 12px; align-items: center; width: 100%; }
  .grid > label { color: var(--muted); }
  .row { display: flex; gap: 8px; align-items: center; }
  .inline { color: var(--muted); }
  .req { color: var(--err); }
  .check { display: flex; gap: 8px; align-items: center; color: var(--text) !important; }
  .hint { color: var(--muted); margin: 0; line-height: 1.5; display: flex; gap: 6px; align-items: flex-start; }
  .hint :global(svg) { margin-top: 2px; }
  .hint.plain { display: block; }
  .muted { color: var(--muted); }
  .fw { border-collapse: collapse; width: 100%; }
  .fw th { text-align: left; color: var(--muted); font-weight: normal; padding: 0 6px 4px 0; }
  .fw td { padding: 3px 6px 3px 0; }
  .fw input[type='text'] { width: 100%; }
  .arrow { color: var(--muted); }
  footer { display: flex; justify-content: flex-end; gap: 8px; padding: 12px 18px; border-top: 1px solid var(--line); }
</style>
