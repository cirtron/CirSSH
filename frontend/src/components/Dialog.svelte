<script lang="ts">
  import { onMount } from 'svelte'
  import { ui, type DialogState } from '../lib/state.svelte'

  let { d }: { d: DialogState } = $props()
  // svelte-ignore state_referenced_locally
  let value = $state(d.value) // the dialog is re-created ({#key}) for each request
  let input: HTMLInputElement | undefined = $state()
  let okBtn: HTMLButtonElement | undefined = $state()

  // Focus once when the dialog opens. (Reading `value` here would re-run this on every
  // keystroke and re-select the text, so each new letter replaced the previous one.)
  onMount(() => {
    if (input) {
      input.focus()
      // Select the name without the extension, like Explorer.
      const dot = value.lastIndexOf('.')
      input.setSelectionRange(0, dot > 0 ? dot : value.length)
    } else okBtn?.focus()
  })

  function close(v: string | null) {
    const resolve = d.resolve // d follows ui.dialog, so read it before clearing
    ui.dialog = null
    resolve(v)
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && close(null)} />

<div class="backdrop">
  <form class="dlg" onsubmit={(e) => { e.preventDefault(); close(d.input ? value : '') }}>
    <header>{d.title}</header>
    <div class="body">
      {#if d.message}<p>{d.message}</p>{/if}
      {#if d.input}<input bind:this={input} type="text" bind:value spellcheck="false" />{/if}
    </div>
    <footer>
      <button type="button" onclick={() => close(null)}>Cancel</button>
      <button bind:this={okBtn} type="submit" class={d.danger ? 'danger' : 'primary'} disabled={d.input && !value.trim()}>{d.okText}</button>
    </footer>
  </form>
</div>

<style>
  .backdrop { position: fixed; inset: 0; background: #0008; display: grid; place-items: center; z-index: 70; }
  .dlg { width: min(440px, 92vw); background: var(--bg2); border: 1px solid var(--line); border-radius: 10px; box-shadow: 0 20px 60px #0008; }
  header { padding: 14px 18px 4px; font-size: 15px; font-weight: 600; }
  .body { padding: 8px 18px 14px; display: flex; flex-direction: column; gap: 10px; }
  p { margin: 0; line-height: 1.5; white-space: pre-wrap; word-break: break-word; }
  footer { display: flex; justify-content: flex-end; gap: 8px; padding: 12px 18px; border-top: 1px solid var(--line); }
</style>
