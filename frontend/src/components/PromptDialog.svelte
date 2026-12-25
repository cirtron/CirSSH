<script lang="ts">
  import type { main } from '../../wailsjs/go/models'
  import { AnswerPrompt } from '../../wailsjs/go/main/App'
  import { ui, type Prompt } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  let { prompt }: { prompt: Prompt } = $props()

  let value = $state('')
  let remember = $state(false)
  let input: HTMLInputElement | undefined = $state()

  const tabTitle = $derived(ui.tabs.find((t) => t.id === prompt.connId)?.title ?? '')

  $effect(() => {
    input?.focus()
  })

  function answer(ok: boolean, v = value) {
    AnswerPrompt(prompt.id, { ok, value: v, remember } as main.PromptAnswer)
    const i = ui.prompts.findIndex((p) => p.id === prompt.id)
    if (i >= 0) ui.prompts.splice(i, 1)
  }

  function keydown(e: KeyboardEvent) {
    if (e.key === 'Escape') answer(prompt.kind === 'conflict' ? true : false, prompt.kind === 'conflict' ? 'cancel' : '')
  }

  const labels: Record<string, string> = {
    overwrite: 'Overwrite',
    skip: 'Skip',
    overwriteAll: 'Overwrite all',
    skipAll: 'Skip all',
    cancel: 'Cancel transfer',
  }
</script>

<svelte:window onkeydown={keydown} />

<div class="backdrop">
  <form class="dlg" onsubmit={(e) => { e.preventDefault(); answer(true) }}>
    <header>
      <Icon name={prompt.kind === 'hostkey' ? 'shield' : prompt.kind === 'conflict' ? 'file' : 'key'} size={18} />
      <span>{prompt.title}</span>
      {#if tabTitle}<span class="tab">{tabTitle}</span>{/if}
    </header>
    <div class="body">
      <p class="msg">{prompt.message}</p>

      {#if prompt.kind === 'secret'}
        <input bind:this={input} type={prompt.echo ? 'text' : 'password'} bind:value autocomplete="off" spellcheck="false" />
        {#if prompt.allowRemember}
          <label class="check"><input type="checkbox" bind:checked={remember} /> Save (encrypted for your Windows account)</label>
        {/if}
      {:else if prompt.kind === 'hostkey'}
        <div class="fp">
          <div><span>Host</span>{prompt.host}</div>
          <div><span>Key type</span>{prompt.keyType}</div>
          <div><span>Fingerprint</span><code>{prompt.fingerprint}</code></div>
        </div>
        <p class="note">Compare the fingerprint with the server's (<code>ssh-keygen -lf /etc/ssh/ssh_host_*_key.pub</code>) before trusting it.</p>
      {/if}
    </div>
    <footer>
      {#if prompt.kind === 'conflict'}
        {#each prompt.choices as c}
          <button type="button" class:primary={c === 'overwrite'} class:danger={c === 'cancel'} onclick={() => answer(true, c)}>{labels[c] ?? c}</button>
        {/each}
      {:else if prompt.kind === 'hostkey'}
        <button type="button" onclick={() => answer(false)}>Cancel</button>
        <button type="submit" class="primary">Trust &amp; connect</button>
      {:else}
        <button type="button" onclick={() => answer(false)}>Cancel</button>
        <button type="submit" class="primary">OK</button>
      {/if}
    </footer>
  </form>
</div>

<style>
  .backdrop { position: fixed; inset: 0; background: #0009; display: grid; place-items: center; z-index: 60; }
  .dlg { width: min(520px, 92vw); background: var(--bg2); border: 1px solid var(--line); border-radius: 10px; box-shadow: 0 20px 60px #0008; }
  header { display: flex; align-items: center; gap: 10px; padding: 14px 18px 4px; font-size: 15px; font-weight: 600; }
  .tab { margin-left: auto; font-size: 12px; font-weight: normal; color: var(--muted); }
  .body { padding: 8px 18px 14px; display: flex; flex-direction: column; gap: 10px; }
  .msg { margin: 0; white-space: pre-wrap; line-height: 1.5; user-select: text; word-break: break-word; }
  .check { display: flex; align-items: center; gap: 8px; color: var(--muted); }
  .fp { background: var(--bg); border: 1px solid var(--line); border-radius: 6px; padding: 10px 12px; display: grid; gap: 6px; user-select: text; }
  .fp span { display: inline-block; width: 90px; color: var(--muted); }
  code { font-family: var(--mono); font-size: 12px; word-break: break-all; }
  .note { margin: 0; color: var(--muted); font-size: 12px; line-height: 1.5; }
  footer { display: flex; justify-content: flex-end; gap: 8px; padding: 12px 18px; border-top: 1px solid var(--line); flex-wrap: wrap; }
</style>
