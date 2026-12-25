// AI assistant state per tab, fed by "ai:event" events from Go (internal/ai Event).

export interface AIStep {
  id: string
  tool: 'run_command' | 'read_file' | 'write_file' | 'continue'
  command: string
  path: string
  content: string
  diff: string
  reason: string
  mode: string
  auto: boolean
  danger: string
  why: string
  status: 'waiting' | 'running' | 'done' | 'skipped' | 'error' | 'stopped'
  output: string
  exit: number
  ms: number
  truncated: boolean
  note: string
}

export interface AIEvent {
  type: 'busy' | 'text-delta' | 'text' | 'step' | 'note' | 'error' | 'usage'
  id: string
  text: string
  step?: AIStep
  busy: boolean
  inputTokens: number
  outputTokens: number
  cachedTokens: number
}

export type AIItem =
  | { kind: 'user'; text: string; attached: number }
  | { kind: 'ai'; id: string; text: string }
  | { kind: 'step'; step: AIStep }
  | { kind: 'note'; text: string }
  | { kind: 'error'; text: string }

export interface AITab {
  items: AIItem[]
  busy: boolean
  mode: string
  usage: { input: number; output: number; cached: number }
}

export const aiTabs: Record<string, AITab> = $state({})

export function aiTab(tabId: string): AITab {
  if (!aiTabs[tabId]) aiTabs[tabId] = { items: [], busy: false, mode: '', usage: { input: 0, output: 0, cached: 0 } }
  return aiTabs[tabId]
}

export function applyAIEvent(tabId: string, e: AIEvent) {
  const t = aiTab(tabId)
  switch (e.type) {
    case 'busy':
      t.busy = e.busy
      break
    case 'text-delta': {
      const it = t.items.find((i) => i.kind === 'ai' && i.id === e.id) as { text: string } | undefined
      if (it) it.text += e.text
      else t.items.push({ kind: 'ai', id: e.id, text: e.text })
      break
    }
    case 'text': {
      const i = t.items.findIndex((x) => x.kind === 'ai' && x.id === e.id)
      if (i >= 0) {
        if (e.text) (t.items[i] as { text: string }).text = e.text
        else t.items.splice(i, 1)
      } else if (e.text.trim()) t.items.push({ kind: 'ai', id: e.id, text: e.text })
      break
    }
    case 'step': {
      if (!e.step) break
      const i = t.items.findIndex((x) => x.kind === 'step' && x.step.id === e.step!.id)
      if (i >= 0) t.items[i] = { kind: 'step', step: e.step }
      else t.items.push({ kind: 'step', step: e.step })
      break
    }
    case 'note':
      t.items.push({ kind: 'note', text: e.text })
      break
    case 'error':
      t.items.push({ kind: 'error', text: e.text })
      break
    case 'usage':
      t.usage = { input: e.inputTokens, output: e.outputTokens, cached: e.cachedTokens }
      break
  }
}

// Steps waiting for the user's decision (for the toolbar badge).
export function waitingCount(tabId: string): number {
  const t = aiTabs[tabId]
  return t ? t.items.filter((i) => i.kind === 'step' && i.step.status === 'waiting').length : 0
}

export function shortTokens(n: number): string {
  return n >= 1_000_000 ? (n / 1_000_000).toFixed(1) + 'M' : n >= 1000 ? (n / 1000).toFixed(1) + 'k' : String(n)
}
