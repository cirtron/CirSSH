import type { ITheme } from '@xterm/xterm'
import type { settings } from '../../wailsjs/go/models'

// Terminal colour themes, selectable in Settings.
export const themes: Record<string, { label: string; theme: ITheme }> = {
  dark: {
    label: 'CirSSH dark',
    theme: {
      background: '#101216', foreground: '#d8dce4', cursor: '#3aa3ff', selectionBackground: '#3a5f8a',
      black: '#1d2027', red: '#ef5f5f', green: '#3fbf7f', yellow: '#e5b04a',
      blue: '#3aa3ff', magenta: '#c678dd', cyan: '#3cc8c8', white: '#d8dce4',
      brightBlack: '#5c6370', brightRed: '#ff7b7b', brightGreen: '#5fdc9a', brightYellow: '#ffd06b',
      brightBlue: '#6cbcff', brightMagenta: '#dd97f0', brightCyan: '#6fe3e3', brightWhite: '#ffffff',
    },
  },
  light: {
    label: 'Light',
    theme: {
      background: '#fbfbf8', foreground: '#2b2f36', cursor: '#1f6fc4', selectionBackground: '#b9d4f2',
      black: '#2b2f36', red: '#c62f2f', green: '#2a8a4a', yellow: '#9a6a00',
      blue: '#1f6fc4', magenta: '#9a3fb5', cyan: '#147f86', white: '#c9ccd2',
      brightBlack: '#6b7280', brightRed: '#e04848', brightGreen: '#36a65c', brightYellow: '#b88400',
      brightBlue: '#3a8ae0', brightMagenta: '#b257cf', brightCyan: '#1c9aa2', brightWhite: '#ffffff',
    },
  },
  solarized: {
    label: 'Solarized dark',
    theme: {
      background: '#002b36', foreground: '#93a1a1', cursor: '#93a1a1', selectionBackground: '#274b55',
      black: '#073642', red: '#dc322f', green: '#859900', yellow: '#b58900',
      blue: '#268bd2', magenta: '#d33682', cyan: '#2aa198', white: '#eee8d5',
      brightBlack: '#586e75', brightRed: '#cb4b16', brightGreen: '#93a1a1', brightYellow: '#839496',
      brightBlue: '#839496', brightMagenta: '#6c71c4', brightCyan: '#93a1a1', brightWhite: '#fdf6e3',
    },
  },
}

export const defaultFont = "'Cascadia Mono', 'Cascadia Code', Consolas, 'Courier New', monospace"

// Colours that can be customised (Settings → Colours → Custom), in display order.
export const colorKeys = [
  'foreground', 'background', 'cursor', 'selectionBackground',
  'black', 'red', 'green', 'yellow', 'blue', 'magenta', 'cyan', 'white',
  'brightBlack', 'brightRed', 'brightGreen', 'brightYellow', 'brightBlue', 'brightMagenta', 'brightCyan', 'brightWhite',
] as const
export type ColorKey = (typeof colorKeys)[number]

// The custom palette: any colour left empty comes from the dark theme.
export function themeOf(name: string, custom?: settings.Palette | null): ITheme {
  if (name !== 'custom') return (themes[name] ?? themes.dark).theme
  const t: ITheme = { ...themes.dark.theme }
  for (const k of colorKeys) {
    const v = custom?.[k]
    if (v) t[k] = v
  }
  return t
}

export function paletteOf(t: ITheme): settings.Palette {
  const p = {} as Record<ColorKey, string>
  for (const k of colorKeys) p[k] = (t[k] as string) ?? ''
  return p as settings.Palette
}
