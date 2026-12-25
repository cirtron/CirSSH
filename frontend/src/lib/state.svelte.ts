import type { main, transfer, settings, store, ai } from '../../wailsjs/go/models'
import { Disconnect, SaveSettings } from '../../wailsjs/go/main/App'
import { aiTabs } from './ai.svelte'

export type TabStatus = 'connecting' | 'connected' | 'closed' | 'error'

export interface Tab {
  id: string
  title: string
  sessionId: string // '' for quick connect
  quick: string // quick-connect target
  status: TabStatus
  error: string
  info: main.ConnInfo | null
}

// Sent by the Go side in the "prompt" event (see app.go Prompt).
export interface Prompt {
  id: string
  connId: string
  kind: 'secret' | 'hostkey' | 'conflict'
  title: string
  message: string
  echo: boolean
  allowRemember: boolean
  host: string
  keyType: string
  fingerprint: string
  choices: string[]
}

export interface Toast {
  id: number
  text: string
  kind: 'error' | 'info'
}

export interface DialogState {
  title: string
  message: string
  input: boolean
  value: string
  okText: string
  danger: boolean
  resolve: (v: string | null) => void
}

export interface MenuItem {
  label: string
  action: () => void
  danger?: boolean
  disabled?: boolean
}

export interface MenuState {
  x: number
  y: number
  items: (MenuItem | null)[] // null = separator
}

export const ui = $state({
  sessions: [] as main.SessionForm[],
  tabs: [] as Tab[],
  active: '',
  prompts: [] as Prompt[],
  toasts: [] as Toast[],
  editing: null as main.SessionForm | null,
  dialog: null as DialogState | null,
  menu: null as MenuState | null,
  jobs: {} as Record<string, transfer.Job[]>, // per tab
  settings: defaultSettings(),
  showSettings: false,
  snippets: [] as store.Snippet[], // saved commands
  snippetEdit: null as store.Snippet | null, // open in SnippetDialog
  aiConfig: { providers: [], default: '', autoReadOnly: true, timeoutSec: 120, mode: 'channel' } as unknown as ai.Config,
  settingsSection: '', // section to scroll to when Settings opens
})

// Saved commands shown for a tab: the global ones plus those saved for its session.
export function snippetsFor(sessionId: string): store.Snippet[] {
  return ui.snippets.filter((s) => !s.sessionId || s.sessionId === sessionId)
}

export function newSnippet(command = '', sessionId = ''): store.Snippet {
  return { id: '', name: '', command, run: false, sessionId } as store.Snippet
}

export function defaultSettings(): settings.Settings {
  return {
    fontSize: 14, fontFamily: '', theme: 'dark', scrollback: 10000, cursorBlink: true, copyOnSelect: true,
    editor: '', dblClickEdit: true, colorLs: true, colors: {} as settings.Palette,
  } as settings.Settings
}

// Font size changes from Ctrl+wheel / Ctrl+= apply at once and are saved shortly after.
let fontSaveTimer = 0
export function setFontSize(size: number) {
  const s = Math.max(8, Math.min(32, Math.round(size)))
  if (s === ui.settings.fontSize) return
  ui.settings.fontSize = s
  clearTimeout(fontSaveTimer)
  fontSaveTimer = setTimeout(() => {
    SaveSettings({ ...ui.settings } as settings.Settings).catch(toast)
  }, 600) as unknown as number
}

let seq = 0
const newTabId = () => `t${Date.now().toString(36)}${(seq++).toString(36)}`

export function openSession(s: main.SessionForm) {
  const id = newTabId()
  ui.tabs.push({ id, title: s.name || s.host, sessionId: s.id, quick: '', status: 'connecting', error: '', info: null })
  ui.active = id
}

export function openQuick(target: string) {
  const id = newTabId()
  ui.tabs.push({ id, title: target, sessionId: '', quick: target, status: 'connecting', error: '', info: null })
  ui.active = id
}

export function closeTab(id: string) {
  const i = ui.tabs.findIndex((t) => t.id === id)
  if (i < 0) return
  Disconnect(id)
  ui.tabs.splice(i, 1)
  delete ui.jobs[id]
  delete aiTabs[id]
  if (ui.active === id) {
    const next = ui.tabs[i] ?? ui.tabs[i - 1]
    ui.active = next ? next.id : ''
  }
}

let toastSeq = 0
export function toast(text: unknown, kind: 'error' | 'info' = 'error') {
  const id = ++toastSeq
  ui.toasts.push({ id, text: String(text), kind })
  setTimeout(() => {
    const i = ui.toasts.findIndex((t) => t.id === id)
    if (i >= 0) ui.toasts.splice(i, 1)
  }, kind === 'error' ? 8000 : 4000)
}

export function askText(title: string, message: string, value = '', okText = 'OK'): Promise<string | null> {
  return new Promise((resolve) => {
    ui.dialog = { title, message, input: true, value, okText, danger: false, resolve }
  })
}

export function confirmBox(title: string, message: string, okText = 'OK', danger = false): Promise<boolean> {
  return new Promise((resolve) => {
    ui.dialog = { title, message, input: false, value: '', okText, danger, resolve: (v) => resolve(v !== null) }
  })
}

export function openMenu(e: MouseEvent, items: (MenuItem | null)[]) {
  e.preventDefault()
  e.stopPropagation()
  ui.menu = { x: e.clientX, y: e.clientY, items }
}

export function newSessionForm(): main.SessionForm {
  return {
    id: '', name: '', folder: '', host: '', port: 22, user: '', authType: 'auto', keyPath: '',
    keepAlive: 30, forwards: [], remoteDir: '', localDir: '', hasPassword: false, hasPassphrase: false,
    password: '', passphrase: '', forgetSecrets: false,
  } as unknown as main.SessionForm
}
