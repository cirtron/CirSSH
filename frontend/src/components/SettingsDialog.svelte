<script lang="ts">
  import { settings } from '../../wailsjs/go/models'
  import { SaveSettings, PickEditor } from '../../wailsjs/go/main/App'
  import { ui, toast, defaultSettings } from '../lib/state.svelte'
  import { themes, defaultFont, themeOf, paletteOf, colorKeys, type ColorKey } from '../lib/themes'
  import Icon from './Icon.svelte'
  import AISettings from './AISettings.svelte'

  let aiSet: AISettings | undefined = $state()

  let f = $state({ ...ui.settings, colors: { ...(ui.settings.colors ?? {}) } as settings.Palette })
  // svelte-ignore state_referenced_locally
  let lastPreset = $state(f.theme === 'custom' ? 'dark' : f.theme)
  const eff = $derived(themeOf(f.theme, f.colors) as Record<ColorKey, string>)

  const colorLabels: Record<ColorKey, string> = {
    foreground: 'Text', background: 'Background', cursor: 'Cursor', selectionBackground: 'Selection',
    black: 'Black', red: 'Red', green: 'Green', yellow: 'Yellow', blue: 'Blue', magenta: 'Magenta', cyan: 'Cyan', white: 'White',
    brightBlack: 'Grey', brightRed: 'Bright red', brightGreen: 'Bright green', brightYellow: 'Bright yellow',
    brightBlue: 'Bright blue', brightMagenta: 'Bright magenta', brightCyan: 'Bright cyan', brightWhite: 'Bright white',
  }
  // What `ls` uses each colour for (bold text is shown in the bright colour).
  const colorUse: Partial<Record<ColorKey, string>> = {
    brightBlue: 'folders', brightGreen: 'programs', brightRed: 'archives', brightCyan: 'links',
    brightMagenta: 'images', brightYellow: 'devices', green: 'folder background', red: 'errors (grep)',
  }

  function themeChanged() {
    if (f.theme !== 'custom') {
      lastPreset = f.theme
      return
    }
    // First time: start from the theme that was selected.
    if (!colorKeys.some((k) => f.colors[k])) f.colors = paletteOf(themes[lastPreset]?.theme ?? themes.dark.theme)
  }
  function startFrom(name: string) {
    f.colors = paletteOf(themes[name].theme)
  }
  function setColor(k: ColorKey, v: string) {
    f.colors = { ...f.colors, [k]: v } as settings.Palette
  }
  let saving = $state(false)

  async function browse() {
    try {
      const p = await PickEditor()
      if (p) f.editor = p
    } catch (e) {
      toast(e)
    }
  }

  async function save(e: Event) {
    e.preventDefault()
    saving = true
    try {
      const s = { ...f, colors: { ...f.colors }, fontSize: Number(f.fontSize) || 14, scrollback: Number(f.scrollback) || 10000 } as settings.Settings
      await aiSet?.save()
      ui.settings = await SaveSettings(s)
      ui.showSettings = false
    } catch (err) {
      toast(err)
    } finally {
      saving = false
    }
  }

  function reset() {
    f = { ...defaultSettings() }
    lastPreset = 'dark'
  }
</script>

<svelte:window onkeydown={(e) => e.key === 'Escape' && (ui.showSettings = false)} />

<div class="backdrop">
  <form class="dlg" onsubmit={save}>
    <header>
      <span>Settings</span>
      <button type="button" class="icon-btn" title="Close" onclick={() => (ui.showSettings = false)}><Icon name="x" /></button>
    </header>

    <div class="body">
      <h3>Terminal</h3>
      <div class="grid">
        <label for="fs">Font size</label>
        <div class="row">
          <input id="fs" type="number" min="8" max="32" bind:value={f.fontSize} style="width:80px" />
          <span class="muted">also <code>Ctrl</code> + mouse wheel, <code>Ctrl+=</code> / <code>Ctrl+-</code> / <code>Ctrl+0</code></span>
        </div>
        <label for="ff">Font</label>
        <input id="ff" type="text" bind:value={f.fontFamily} placeholder={defaultFont} spellcheck="false" />
        <label for="th">Colours</label>
        <select id="th" bind:value={f.theme} onchange={themeChanged}>
          {#each Object.entries(themes) as [k, t]}<option value={k}>{t.label}</option>{/each}
          <option value="custom">Custom…</option>
        </select>
        {#if f.theme === 'custom'}
          <span></span>
          <div class="custom">
            <div class="row start">
              <span class="muted">Start from:</span>
              {#each Object.entries(themes) as [k, t]}<button type="button" class="small" onclick={() => startFrom(k)}>{t.label}</button>{/each}
            </div>
            <div class="swatches">
              {#each colorKeys as k}
                <label class="sw" title={colorUse[k] ? `${colorLabels[k]} — ls ${colorUse[k]}` : colorLabels[k]}>
                  <input type="color" value={eff[k]} oninput={(e) => setColor(k, e.currentTarget.value)} />
                  <span>{colorLabels[k]}{#if colorUse[k]}<small>{colorUse[k]}</small>{/if}</span>
                </label>
              {/each}
            </div>
          </div>
        {/if}
        <span></span>
        <div class="preview" style="background:{eff.background}; color:{eff.foreground}">
          <div><b style="color:{eff.brightGreen}">deploy@web1</b>:<b style="color:{eff.brightBlue}">~</b>$ ls</div>
          <div>
            <b style="color:{eff.brightBlue}">app</b>&nbsp; <b style="color:{eff.brightGreen}">deploy.sh</b>&nbsp; <b style="color:{eff.brightRed}">site.tar.gz</b>&nbsp;
            <b style="color:{eff.brightCyan}">current</b>&nbsp; <b style="color:{eff.brightMagenta}">photo.png</b>&nbsp; notes.txt&nbsp;
            <span style="color:{eff.black}; background:{eff.green}">tmp</span>&nbsp; <span style="color:{eff.blue}; background:{eff.green}">shared</span>
          </div>
          <div><b style="color:{eff.brightGreen}">deploy@web1</b>:<b style="color:{eff.brightBlue}">~</b>$ grep -n error app.log</div>
          <div><span style="color:{eff.green}">12</span><span style="color:{eff.cyan}">:</span>disk <b style="color:{eff.brightRed}">error</b> on <span style="background:{eff.selectionBackground}">/dev/sdb</span><span class="cur" style="background:{eff.cursor}">&nbsp;</span></div>
        </div>
        <label for="sb">History lines</label>
        <input id="sb" type="number" min="500" max="100000" step="500" bind:value={f.scrollback} style="width:110px" />
        <span></span>
        <label class="check"><input type="checkbox" bind:checked={f.cursorBlink} /> Blinking cursor</label>
        <span></span>
        <label class="check"><input type="checkbox" bind:checked={f.copyOnSelect} /> Copy text when selected with the mouse</label>
        <span></span>
        <label class="check" title="After login, when the server shows a normal $ or # prompt (bash or zsh), CirSSH quietly runs: alias ls='ls --color=auto'. Skipped if ls is already an alias."><input type="checkbox" bind:checked={f.colorLs} /> Colour file names in <code>ls</code> on servers that don't already</label>
      </div>

      <h3>Server files</h3>
      <div class="grid">
        <label for="ed">Editor</label>
        <div class="row">
          <input id="ed" type="text" bind:value={f.editor} placeholder="Notepad" spellcheck="false" style="flex:1" />
          <button type="button" onclick={browse}>Browse…</button>
        </div>
        <label for="dc">Double-click</label>
        <select id="dc" bind:value={f.dblClickEdit}>
          <option value={true}>Edit the file (upload on every save)</option>
          <option value={false}>Download the file</option>
        </select>
      </div>
      <p class="hint">Edited files are copied to a temp folder and uploaded back each time you save them in the editor. Pick e.g. <code>Code.exe</code> or <code>notepad++.exe</code> to use another editor.</p>

      <AISettings bind:this={aiSet} />
    </div>

    <footer>
      <button type="button" class="left" onclick={reset}>Reset to defaults</button>
      <button type="button" onclick={() => (ui.showSettings = false)}>Cancel</button>
      <button type="submit" class="primary" disabled={saving}>Save</button>
    </footer>
  </form>
</div>

<style>
  .backdrop { position: fixed; inset: 0; background: #0009; display: grid; place-items: center; z-index: 50; }
  .dlg { width: min(700px, 94vw); max-height: 90vh; background: var(--bg2); border: 1px solid var(--line); border-radius: 10px; display: flex; flex-direction: column; box-shadow: 0 20px 60px #0008; }
  header { display: flex; justify-content: space-between; align-items: center; padding: 12px 14px 8px 18px; font-size: 15px; font-weight: 600; }
  .body { padding: 4px 18px 16px; overflow: auto; display: flex; flex-direction: column; gap: 10px; }
  h3 { margin: 10px 0 2px; font-size: 12px; text-transform: uppercase; letter-spacing: 0.6px; color: var(--muted); font-weight: 600; }
  .grid { display: grid; grid-template-columns: 110px 1fr; gap: 10px 12px; align-items: center; }
  .grid > label { color: var(--muted); }
  .grid > label.check { color: var(--text); display: flex; gap: 8px; align-items: center; }
  .row { display: flex; gap: 8px; align-items: center; }
  .muted { color: var(--muted); font-size: 12px; }
  .hint { color: var(--muted); margin: 0; line-height: 1.5; font-size: 12px; }
  code { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 11px; background: var(--bg); padding: 1px 4px; border-radius: 3px; }
  .custom { display: flex; flex-direction: column; gap: 8px; }
  .start { flex-wrap: wrap; }
  .small { padding: 2px 8px; font-size: 12px; }
  .swatches { display: grid; grid-template-columns: repeat(4, 1fr); gap: 6px 10px; }
  .sw { display: flex; align-items: center; gap: 6px; font-size: 12px; cursor: pointer; min-width: 0; }
  .sw span { display: flex; flex-direction: column; line-height: 1.15; min-width: 0; }
  .sw small { color: var(--muted); font-size: 10px; }
  .sw input { width: 26px; height: 22px; padding: 0; border: 1px solid var(--line); border-radius: 4px; background: none; flex: none; cursor: pointer; }
  .preview { font-family: 'Cascadia Mono', Consolas, monospace; font-size: 12px; line-height: 1.5; padding: 8px 10px; border-radius: 6px; border: 1px solid var(--line); white-space: nowrap; overflow: hidden; }
  .preview .cur { display: inline-block; width: 7px; }
  footer { display: flex; justify-content: flex-end; gap: 8px; padding: 12px 18px; border-top: 1px solid var(--line); }
  footer .left { margin-right: auto; }
</style>
