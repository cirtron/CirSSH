<script lang="ts">
  import { ui, type MenuState } from '../lib/state.svelte'

  let { m }: { m: MenuState } = $props()
  let el: HTMLDivElement | undefined = $state()
  // svelte-ignore state_referenced_locally
  let pos = $state({ x: m.x, y: m.y }) // re-created ({#key}) for each menu

  $effect(() => {
    if (!el) return
    const r = el.getBoundingClientRect()
    pos = {
      x: Math.min(m.x, window.innerWidth - r.width - 4),
      y: Math.min(m.y, window.innerHeight - r.height - 4),
    }
  })

  const close = () => (ui.menu = null)
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && close()} onblur={close} />

<div class="catcher" role="presentation" onmousedown={close} oncontextmenu={(e) => { e.preventDefault(); close() }}></div>
<div class="menu" bind:this={el} style="left:{pos.x}px; top:{pos.y}px" role="menu">
  {#each m.items as it}
    {#if it}
      <button role="menuitem" class:danger={it.danger} disabled={it.disabled} onclick={() => { close(); it.action() }}>{it.label}</button>
    {:else}
      <div class="sep"></div>
    {/if}
  {/each}
</div>

<style>
  .catcher { position: fixed; inset: 0; z-index: 80; }
  .menu {
    position: fixed;
    z-index: 81;
    min-width: 180px;
    background: var(--bg3);
    border: 1px solid var(--line);
    border-radius: 7px;
    padding: 4px;
    box-shadow: 0 10px 30px #0009;
    display: flex;
    flex-direction: column;
  }
  button { background: none; border: none; justify-content: flex-start; padding: 6px 12px; border-radius: 4px; }
  button:hover:not(:disabled) { background: var(--accent2) !important; color: #fff; }
  button.danger { color: var(--err); background: none; }
  .sep { height: 1px; background: var(--line); margin: 4px 6px; }
</style>
