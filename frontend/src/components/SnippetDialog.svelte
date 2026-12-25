<script lang="ts">
  import type { store } from '../../wailsjs/go/models'
  import { SaveSnippet, DeleteSnippet } from '../../wailsjs/go/main/App'
  import { ui, toast, confirmBox } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  // svelte-ignore state_referenced_locally
  let f = $state({ ...ui.snippetEdit! })
  let saving = $state(false)
  let cmdEl: HTMLTextAreaElement | undefined = $state()
  const isNew = !f.id

  $effect(() => {
    cmdEl?.focus()
  })

  const close = () => (ui.snippetEdit = null)

  async function save(e: Event) {
    e.preventDefault()
    if (!f.command.trim()) {
      toast('Type the command to save.')
      cmdEl?.focus()
      return
    }
    saving = true
    try {
      ui.snippets = await SaveSnippet({ ...f } as store.Snippet)
      close()
    } catch (err) {
      toast(err)
    } finally {
      saving = false
    }
  }

  async function remove() {
    if (!(await confirmBox('Delete command', `Delete saved command "${f.name}"?`, 'Delete', true))) return
    try {
      ui.snippets = await DeleteSnippet(f.id)
      close()
    } catch (err) {
      toast(err)
    }
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'Escape' && !ui.dialog) close()
    else if (e.key === 'Enter' && e.ctrlKey) save(e)
  }
</script>

<svelte:window onkeydown={key} />

<div class="backdrop">
  <form class="dlg" onsubmit={save}>
    <header>
      <span>{isNew ? 'New saved command' : 'Edit saved command'}</span>
      <button type="button" class="icon-btn" title="Close" onclick={close}><Icon name="x" /></button>
    </header>

    <div class="body">
      <div class="grid">
        <label for="sn-name">Name</label>
        <input id="sn-name" type="text" bind:value={f.name} placeholder="e.g. Disk usage (default: the first line of the command)" spellcheck="false" />

        <label for="sn-cmd" class="top">Command</label>
        <textarea id="sn-cmd" bind:this={cmdEl} bind:value={f.command} rows="6" spellcheck="false" placeholder="df -h"></textarea>

        <span></span>
        <label class="check"><input type="checkbox" bind:checked={f.run} /> Run immediately (press Enter after sending)</label>

        <label for="sn-for">Show for</label>
        <select id="sn-for" bind:value={f.sessionId}>
          <option value="">All sessions</option>
          {#each ui.sessions as s}<option value={s.id}>Only {s.name} — {s.host}</option>{/each}
        </select>
      </div>
      <p class="hint">
        Send it with the <b>Commands</b> button above the terminal or <code>Ctrl+Shift+Space</code>.
        Several lines are sent as one paste. Without <i>Run immediately</i> the text is only typed at the prompt, so you can change it before pressing Enter.
      </p>
    </div>

    <footer>
      {#if !isNew}<button type="button" class="left danger" onclick={remove}><Icon name="trash" size={13} />Delete</button>{/if}
      <button type="button" onclick={close}>Cancel</button>
      <button type="submit" class="primary" disabled={saving} title="Ctrl+Enter">Save</button>
    </footer>
  </form>
</div>

<style>
  .backdrop { position: fixed; inset: 0; background: #0009; display: grid; place-items: center; z-index: 50; }
  .dlg { width: min(600px, 94vw); max-height: 90vh; background: var(--bg2); border: 1px solid var(--line); border-radius: 10px; display: flex; flex-direction: column; box-shadow: 0 20px 60px #0008; }
  header { display: flex; justify-content: space-between; align-items: center; padding: 12px 14px 8px 18px; font-size: 15px; font-weight: 600; }
  .body { padding: 4px 18px 16px; overflow: auto; display: flex; flex-direction: column; gap: 12px; }
  .grid { display: grid; grid-template-columns: 90px 1fr; gap: 10px 12px; align-items: center; }
  .grid > label { color: var(--muted); }
  .grid > label.top { align-self: start; padding-top: 6px; }
  .grid > label.check { color: var(--text); display: flex; gap: 8px; align-items: center; }
  textarea { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 12px; resize: vertical; min-height: 70px; }
  .hint { color: var(--muted); margin: 0; line-height: 1.5; font-size: 12px; }
  code { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 11px; background: var(--bg); padding: 1px 4px; border-radius: 3px; }
  footer { display: flex; justify-content: flex-end; gap: 8px; padding: 12px 18px; border-top: 1px solid var(--line); }
  footer .left { margin-right: auto; display: inline-flex; align-items: center; gap: 4px; }
  .danger { color: var(--err); }
</style>
