<script lang="ts">
  import type { transfer } from '../../wailsjs/go/models'
  import { CancelTransfer, ClearTransfers } from '../../wailsjs/go/main/App'
  import { ui } from '../lib/state.svelte'
  import { size } from '../lib/format'
  import Icon from './Icon.svelte'

  let { tabId }: { tabId: string } = $props()
  let open = $state(true)

  const jobs = $derived(ui.jobs[tabId] ?? [])
  // Running and queued first, then the most recent finished ones.
  const shown = $derived.by(() => {
    const live = jobs.filter((j) => j.state === 'running' || j.state === 'queued')
    const rest = jobs.filter((j) => !(j.state === 'running' || j.state === 'queued')).reverse()
    return [...live, ...rest]
  })
  const active = $derived(jobs.filter((j) => j.state === 'running' || j.state === 'queued').length)
  const finished = $derived(jobs.length - active)

  function pct(j: transfer.Job) {
    if (j.state === 'done') return 100
    return j.total > 0 ? Math.min(100, (j.done / j.total) * 100) : 0
  }

  function eta(j: transfer.Job) {
    if (j.state !== 'running' || j.speed <= 0 || j.total <= j.done) return ''
    const s = Math.round((j.total - j.done) / j.speed)
    return s >= 3600 ? `${Math.floor(s / 3600)}h ${Math.floor((s % 3600) / 60)}m` : s >= 60 ? `${Math.floor(s / 60)}m ${s % 60}s` : `${s}s`
  }

  function clear() {
    ClearTransfers(tabId)
    ui.jobs[tabId] = jobs.filter((j) => j.state === 'running' || j.state === 'queued')
  }
</script>

{#if jobs.length}
  <div class="xfers">
    <div class="head">
      <button class="toggle" onclick={() => (open = !open)}>
        <span class="chev" class:open><Icon name="chevron" size={12} /></span>
        Transfers {#if active}<span class="badge">{active} active</span>{/if}
      </button>
      <button class="icon-btn" disabled={!finished} onclick={clear} title="Clear finished">Clear finished</button>
    </div>
    {#if open}
      <div class="list">
        {#each shown as j (j.id)}
          <div class="job {j.state}">
            <span class="dir" title={j.direction}><Icon name={j.direction === 'upload' ? 'upload' : 'download'} size={14} /></span>
            <div class="info">
              <div class="top">
                <span class="name" title="{j.src} → {j.dstDir}">{j.name}</span>
                <span class="state">
                  {#if j.state === 'running'}
                    {size(j.done)} / {size(j.total)} · {size(j.speed)}/s {eta(j) ? '· ' + eta(j) : ''}
                  {:else if j.state === 'done'}
                    Done · {size(j.total)}{j.files > 1 ? ` · ${j.files} files` : ''}{j.skipped ? ` · ${j.skipped} skipped` : ''}
                  {:else if j.state === 'error'}
                    Failed
                  {:else if j.state === 'canceled'}
                    Canceled
                  {:else}
                    Queued
                  {/if}
                </span>
              </div>
              <div class="bar"><div class="fill" style="width:{pct(j)}%"></div></div>
              {#if j.state === 'error'}<div class="err" title={j.error}>{j.error}</div>
              {:else if j.state === 'running' && j.files > 1}<div class="cur" title={j.current}>{j.filesDone}/{j.files} · {j.current}</div>{/if}
            </div>
            {#if j.state === 'running' || j.state === 'queued'}
              <button class="icon-btn" title="Cancel" onclick={() => CancelTransfer(tabId, j.id)}><Icon name="x" size={14} /></button>
            {/if}
          </div>
        {/each}
      </div>
    {/if}
  </div>
{/if}

<style>
  .xfers { border-top: 1px solid var(--line); background: var(--bg2); flex: none; }
  .head { display: flex; align-items: center; justify-content: space-between; padding: 2px 8px; }
  .toggle { background: none; border: none; padding: 4px; gap: 6px; color: var(--muted); }
  .toggle:hover { background: none !important; color: var(--text); }
  .chev { display: flex; transition: transform 0.12s; }
  .chev.open { transform: rotate(90deg); }
  .badge { background: var(--accent2); color: #fff; border-radius: 9px; padding: 0 7px; font-size: 11px; }
  .head .icon-btn { font-size: 12px; padding: 2px 8px; }
  .list { max-height: 150px; overflow: auto; padding: 0 8px 6px; display: flex; flex-direction: column; gap: 4px; }
  .job { display: flex; align-items: center; gap: 10px; background: var(--bg); border-radius: 5px; padding: 5px 8px; }
  .dir { color: var(--accent); display: flex; }
  .info { flex: 1; min-width: 0; }
  .top { display: flex; justify-content: space-between; gap: 10px; font-size: 12px; }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .state { color: var(--muted); white-space: nowrap; font-variant-numeric: tabular-nums; }
  .bar { height: 4px; background: var(--bg4); border-radius: 2px; margin-top: 4px; overflow: hidden; }
  .fill { height: 100%; background: var(--accent); transition: width 0.2s; }
  .done .fill { background: var(--ok); }
  .error .fill { background: var(--err); }
  .canceled .fill { background: var(--muted); }
  .err, .cur { font-size: 11px; margin-top: 3px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .err { color: var(--err); }
  .cur { color: var(--muted); }
</style>
