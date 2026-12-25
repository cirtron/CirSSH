<script lang="ts">
  import { ui } from '../lib/state.svelte'
</script>

<div class="toasts">
  {#each ui.toasts as t (t.id)}
    <div class="toast {t.kind}" role="alert">
      <span>{t.text}</span>
      <button class="icon-btn" onclick={() => ui.toasts.splice(ui.toasts.indexOf(t), 1)}>✕</button>
    </div>
  {/each}
</div>

<style>
  .toasts { position: fixed; right: 16px; bottom: 36px; display: flex; flex-direction: column; gap: 8px; z-index: 90; max-width: 460px; }
  .toast {
    display: flex;
    gap: 10px;
    align-items: flex-start;
    background: var(--bg3);
    border: 1px solid var(--line);
    border-left: 4px solid var(--accent);
    border-radius: 6px;
    padding: 10px 8px 10px 12px;
    box-shadow: 0 8px 24px #0008;
    line-height: 1.45;
    user-select: text;
    word-break: break-word;
  }
  .toast.error { border-left-color: var(--err); }
  .toast span { flex: 1; }
  .toast button { padding: 0 4px; }
</style>
