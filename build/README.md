# build/

Assets that Wails uses to build `CirSSH.exe`, and the build output.

| Path | What it is |
|------|------------|
| `appicon.png` | App icon (1024×1024), drawn by `scripts/make-icon.py` |
| `windows/icon.ico` | Windows icon, generated from `appicon.png` when it is missing |
| `windows/info.json` | Version information shown in the exe's *Properties → Details*; filled in from `wails.json` |
| `windows/wails.exe.manifest` | Windows application manifest (per-monitor DPI awareness, common controls v6) |
| `windows/installer/` | NSIS installer scripts (not used yet, see below) |
| `darwin/` | macOS files from the Wails template; unused, CirSSH targets Windows only |
| `bin/CirSSH.exe` | Build output of `scripts/build-windows.sh` (not in git) |

## Version and company name

Edit the `author` and `info` blocks in `../wails.json`:

```json
"author": { "name": "Cirtron Technology Development Ltd.", "email": "info@cirtron.com" },
"info": {
  "companyName": "Cirtron Technology Development Ltd.",
  "productName": "CirSSH",
  "productVersion": "1.1.0",
  "copyright": "Copyright © 2026 Cirtron Technology Development Ltd. All rights reserved.",
  "comments": "SSH terminal, SFTP file transfer and AI assistant for Windows. https://www.cirtron.com"
}
```

`companyName` is also the *Publisher* of the NSIS installer. `windows/info.json` only holds placeholders such as `{{.Info.ProductVersion}}`; the next build fills them in.

## Icon

```bash
python3 scripts/make-icon.py build/appicon.png   # redraw the PNG (no extra libraries needed)
rm build/windows/icon.ico                         # Wails regenerates it from appicon.png
./scripts/build-windows.sh
```

To use your own design, replace `appicon.png` (square PNG, ideally 1024×1024) and delete `icon.ico`.

## Installer (optional, not set up yet)

CirSSH runs as a single exe, so no installer is needed. To build one with a Start-menu shortcut and
an uninstaller, install NSIS (`makensis`, e.g. `sudo apt install nsis`) and run:

```bash
wails build -platform windows/amd64 -nsis
```

The installer is written to `bin/` and uses the scripts in `windows/installer/`.
