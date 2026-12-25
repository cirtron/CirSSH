<script lang="ts">
  import { tick } from 'svelte'
  import type { store } from '../../wailsjs/go/models'
  import { DeleteSnippet, SaveSnippet } from '../../wailsjs/go/main/App'
  import { ui, snippetsFor, openMenu, confirmBox, toast } from '../lib/state.svelte'
  import Icon from './Icon.svelte'

  let {
    sessionId,
    onSend,
    onClose,
    onNew,
  }: { sessionId: string; onSend: (s: store.Snippet) => void; onClose: () => void; onNew: () => void } = $props()

  let filter = $state('')
  let sel = $state(0)
  let input: HTMLInputElement | undefined = $state()
  let listEl: HTMLDivElement | undefined = $state()

  const all = $derived(snippetsFor(sessionId))
  const shown = $derived.by(() => {
    const q = filter.trim().toLowerCase()
    return q ? all.filter((s) => s.name.toLowerCase().includes(q) || s.command.toLowerCase().includes(q)) : all
  })
  const firstLine = (c: string) => {
    const lines = c.split('\n')
    return lines[0] + (lines.length > 1 ? `  … (+${lines.length - 1} line${lines.length > 2 ? 's' : ''})` : '')
  }
  const sessionName = (id: string) => ui.sessions.find((s) => s.id === id)?.name ?? ''

  $effect(() => {
    input?.focus()
  })
  $effect(() => {
    if (sel >= shown.length) sel = Math.max(0, shown.length - 1)
  })

  async function move(d: number) {
    if (!shown.length) return
    sel = (sel + d + shown.length) % shown.length
    await tick()
    listEl?.querySelector('.row.on')?.scrollIntoView({ block: 'nearest' })
  }

  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      move(1)
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      move(-1)
    } else if (e.key === 'Enter') {
      e.preventDefault()
      if (shown[sel]) onSend(shown[sel])
    } else if (e.key === 'Escape') {
      e.preventDefault()
      e.stopPropagation()
      onClose()
    }
  }

  function edit(s: store.Snippet) {
    onClose()
    ui.snippetEdit = { ...s } as store.Snippet
  }

  async function duplicate(s: store.Snippet) {
    try {
      ui.snippets = await SaveSnippet({ ...s, id: '', name: s.name + ' (copy)' } as store.Snippet)
    } catch (e) {
      toast(e)
    }
  }

  async function remove(s: store.Snippet) {
    onClose()
    if (!(await confirmBox('Delete command', `Delete saved command "${s.name}"?`, 'Delete', true))) return
    try {
      ui.snippets = await DeleteSnippet(s.id)
    } catch (e) {
      toast(e)
    }
  }

  function rowMenu(e: MouseEvent, s: store.Snippet) {
    openMenu(e, [
      { label: s.run ? 'Run' : 'Paste', action: () => onSend(s) },
      null,
      { label: 'Edit…', action: () => edit(s) },
      { label: 'Duplicate', action: () => duplicate(s) },
      null,
      { label: 'Delete', action: () => remove(s), danger: true },
    ])
  }
</script>

<div class="catcher" role="presentation" onmousedown={onClose}></div>
<!-- svelte-ignore a11y_no_static_element_interactions -->
<div class="pop" oncontextmenu={(e) => { e.preventDefault(); e.stopPropagation() }}>
  <div class="head">
    <Icon name="search" size={13} />
    <input bind:this={input} type="text" bind:value={filter} oninput={() => (sel = 0)} onkeydown={key} placeholder="Filter saved commands" spellcheck="false" />
  </div>

  <div class="list" bind:this={listEl}>
    {#each shown as s, i (s.id)}
      <!-- svelte-ignore a11y_click_events_have_key_events -->
      <div
        class="row"
        class:on={i === sel}
        role="option"
        tabindex="-1"
        aria-selected={i === sel}
        title={s.command + (s.run ? '\n\n(click to run)' : '\n\n(click to paste — press Enter yourself)')}
        onclick={() => onSend(s)}
        onmousemove={() => (sel = i)}
        oncontextmenu={(e) => rowMenu(e, s)}
      >
        <div class="text">
          <div class="name">
            {s.name}
            {#if s.sessionId}<span class="tag" title="Only shown for this session">{sessionName(s.sessionId)}</span>{/if}
          </div>
          <div class="cmd">{firstLine(s.command)}</div>
        </div>
        <span class="mode" title={s.run ? 'Runs at once (presses Enter)' : 'Pastes only'}>{s.run ? '↵' : ''}</span>
        <button class="icon-btn ed" title="Edit" onclick={(e) => { e.stopPropagation(); edit(s) }}><Icon name="edit" size={13} /></button>
      </div>
    {:else}
      <div class="empty">
        {#if all.length}
          No saved command matches “{filter}”.
        {:else}
          No saved commands yet.<br />Save commands you type often and send them to the terminal with one click.
        {/if}
      </div>
    {/each}
  </div>

  <div class="foot">
    <button class="new" onclick={onNew}><Icon name="plus" size={13} />New command…</button>
    <span class="hint">↑↓ Enter · right-click to edit</span>
  </div>
</div>

<style>
  .catcher { position: fixed; inset: 0; z-index: 40; }
  .pop {
    position: absolute; top: calc(100% + 4px); right: 0; z-index: 41; width: 380px; max-width: 80vw;
    background: var(--bg2); border: 1px solid var(--line); border-radius: 8px; box-shadow: 0 10px 30px #0009;
    display: flex; flex-direction: column; overflow: hidden;
  }
  .head { display: flex; align-items: center; gap: 6px; padding: 8px 10px; border-bottom: 1px solid var(--line); color: var(--muted); }
  .head input { flex: 1; padding: 4px 8px; }
  .list { max-height: 340px; overflow: auto; padding: 4px; }
  .row { display: flex; align-items: center; gap: 8px; padding: 6px 8px; border-radius: 5px; cursor: pointer; }
  .row.on { background: var(--bg4); }
  .text { flex: 1; min-width: 0; }
  .name { font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .tag { font-weight: 400; font-size: 10px; color: var(--accent); border: 1px solid var(--accent2); border-radius: 8px; padding: 0 6px; margin-left: 4px; }
  .cmd { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 11px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .mode { width: 14px; color: var(--ok); font-weight: 700; text-align: center; }
  .ed { visibility: hidden; }
  .row:hover .ed, .row.on .ed { visibility: visible; }
  .empty { padding: 16px 12px; color: var(--muted); text-align: center; line-height: 1.5; }
  .foot { display: flex; align-items: center; gap: 8px; padding: 6px 8px; border-top: 1px solid var(--line); }
  .foot .new { display: inline-flex; align-items: center; gap: 4px; padding: 3px 10px; }
  .foot .hint { margin-left: auto; color: var(--muted); font-size: 11px; }
</style>
