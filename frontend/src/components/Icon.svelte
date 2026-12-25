<script lang="ts">
  let { name, size = 16 }: { name: string; size?: number } = $props()

  // 24x24 stroke icons
  const paths: Record<string, string> = {
    folder: 'M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2.5h8.5A1.5 1.5 0 0 1 21 9v9.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5z',
    file: 'M6 3h8l4 4v14H6z M14 3v4h4',
    link: 'M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1 M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1',
    up: 'M12 19V5 M5 12l7-7 7 7',
    down: 'M12 5v14 M5 12l7 7 7-7',
    more: 'M5 12h.01 M12 12h.01 M19 12h.01',
    settings: 'M4 6h9 M17 6h3 M4 12h3 M11 12h9 M4 18h11 M19 18h1 M15 4v4 M9 10v4 M17 16v4',
    home: 'M3 11l9-8 9 8 M5 10v10h5v-6h4v6h5V10',
    refresh: 'M20 11a8 8 0 1 0-2.3 5.7 M20 4v7h-7',
    newfolder: 'M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2.5h8.5A1.5 1.5 0 0 1 21 9v9.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5z M12 11v6 M9 14h6',
    trash: 'M4 7h16 M9 7V4h6v3 M6 7l1 13h10l1-13',
    edit: 'M4 20h4L19 9l-4-4L4 16z M14 6l4 4',
    upload: 'M12 16V4 M7 9l5-5 5 5 M4 20h16',
    download: 'M12 4v12 M7 11l5 5 5-5 M4 20h16',
    right: 'M5 12h14 M13 6l6 6-6 6',
    left: 'M19 12H5 M11 6l-6 6 6 6',
    plus: 'M12 5v14 M5 12h14',
    x: 'M6 6l12 12 M18 6L6 18',
    terminal: 'M4 5h16v14H4z M7 9l3 3-3 3 M12 15h5',
    command: 'M4 6l5 5-5 5 M11 18h9 M14 6h6 M14 11h6',
    server: 'M4 4h16v6H4z M4 14h16v6H4z M8 7h.01 M8 17h.01',
    key: 'M15 3a6 6 0 1 1-5.2 9L3 18.8V21h3v-2h2v-2h2l1.2-1.2A6 6 0 0 1 15 3z M16.5 7.5h.01',
    copy: 'M8 8h12v12H8z M16 8V4H4v12h4',
    play: 'M7 4l13 8-13 8z',
    plug: 'M9 2v5 M15 2v5 M6 7h12v4a6 6 0 0 1-12 0z M12 17v5',
    files: 'M3 6.5A1.5 1.5 0 0 1 4.5 5H9l2 2.5h8.5A1.5 1.5 0 0 1 21 9v9.5a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5z',
    chevron: 'M9 6l6 6-6 6',
    sparkle: 'M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8z M19 15l.8 2.2L22 18l-2.2.8L19 21l-.8-2.2L16 18l2.2-.8z',
    search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14z M20 20l-4-4',
    shield: 'M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z',
    drive: 'M3 14h18v6H3z M5 14l2-9h10l2 9 M17 17h.01',
  }
</script>

<svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"
  stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" class="icon">
  <path d={paths[name] ?? paths.file} />
</svg>

<style>
  .icon { flex: none; display: block; }
</style>
