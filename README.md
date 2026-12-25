# CirSSH

English | [繁體中文](README.zh-HK.md)

SSH terminal, SFTP file transfer and AI assistant for Windows, in a single `.exe`.

Version 1.1.0 · Developed by Cirtron Technology Development Ltd.

## Features

**Terminal**
- Tabbed terminals (xterm.js, 256 colours) that resize with the window
- Copy by selecting with the mouse; paste with right-click, `Ctrl+Shift+V` or `Shift+Insert`
- Find in the terminal output (`Ctrl+Shift+F`): every match highlighted, match case, next / previous
- **Saved commands:** keep commands you use often and send them to the terminal with one click
  (see below)
- Font size with `Ctrl` + mouse wheel or `Ctrl+=` / `Ctrl+-` / `Ctrl+0`
- Colours: three themes, or your own text, background, cursor, selection and 16 basic colours
  (the ones `ls` uses for folders, programs, archives, links and coloured backgrounds), with a preview
- File names in `ls` are coloured even on servers that don't set it up (can be turned off)
- Press `Enter` in a disconnected tab (or click **Reconnect**) to connect again

**AI assistant** (see below)
- Ask an AI to set up or debug the server: it runs commands, reads files and proposes changes
- Works with your **Claude subscription** through the Claude Code installed on the PC (no API key),
  with **Claude** through the Anthropic API, and with any **OpenAI-compatible** server (Ollama,
  LM Studio, vLLM, OpenAI, DeepSeek …), so it can also run fully on your own network
- Read-only commands run by themselves; anything that changes the server waits for your **Run**,
  and you can edit the command first. File changes show a diff and keep a backup.

**File transfer**
- **This PC** and **Server** panes, hidden until you click **Files** (or press `Ctrl+Shift+E`)
  so the terminal gets the whole window. While they are hidden, the **Files** button shows how many
  transfers are running.
- Browse both sides; rename, delete, new folder, and change permissions on the server
- Drag files and folders between the panes, or drop them from Windows Explorer onto the Server
  pane or the terminal to upload them
- Whole folders are copied; the transfer queue shows progress, speed and time left, with cancel
- Asks before overwriting: overwrite, skip, overwrite all, skip all

**Edit server files in your own editor**
- Double-click a file in the Server pane, or press `F4`, or right-click → **Edit**
- It opens in Notepad, or in the editor you choose in Settings (e.g. Notepad++, VS Code)
- Every time you save, the file is uploaded back to the server; it keeps its owner and permissions
- If someone else changed the server copy in the meantime, you are asked before it is overwritten
- Files up to 50 MB; download larger ones instead

**Sessions and security**
- Saved sessions, grouped in folders. Every session has a name; the sidebar shows the name and,
  under it, the IP address or host name (plus the port if it is not 22).
- Quick connect without saving: type `user@host:port` at the top of the sidebar
- **Export / import the session list** (see below) to move it to another PC or keep a backup
- Login with password, keyboard-interactive, OpenSSH/PEM keys and PuTTY `.ppk` keys (v2 and v3),
  with or without a passphrase
- Saved passwords and passphrases are encrypted with Windows DPAPI: only your Windows account on
  this PC can read them
- Host keys are checked: a new server shows its fingerprint for you to confirm; a changed key is refused
- Local (`-L`) and remote (`-R`) port forwarding per session; keep-alive

## Download

Download `CirSSH.exe` from the [Releases](../../releases) page of this repository. It runs on
Windows 10/11 x64 and needs no installation (see [Requirements](#requirements)).

## Getting started

1. Copy `CirSSH.exe` to the PC and run it. No installation is needed.
2. Click **+** next to *Sessions*, enter a **Name** and the **Host** (IP address or host name),
   and optionally the user and login method. Click **Save & connect**.
3. The first time, check the server's fingerprint and click **Trust & connect**. Enter the password
   if asked; tick *Save* to keep it, encrypted for your Windows account.
4. Click **Files** in the tab's toolbar to show the file panes. Drag files between them to transfer.
5. Double-click a file in the Server pane to edit it. Save in the editor and it is uploaded.

Next time, double-click the session in the sidebar to connect.

## Settings

Open them with the sliders button at the top left of the window.

| Setting | Default | What it does |
|---------|---------|--------------|
| Font size | 14 | Terminal font size (8–32) for all tabs. `Ctrl` + mouse wheel changes it too. |
| Font | Cascadia Mono, Consolas… | Terminal font; leave empty for the default list |
| Colours | CirSSH dark | Terminal theme: CirSSH dark, Light, Solarized dark, or **Custom…** to pick each colour (see below) |
| History lines | 10000 | Lines you can scroll back in each terminal (500–100000) |
| Blinking cursor | on | |
| Copy text when selected | on | Selecting text with the mouse copies it to the clipboard |
| Colour file names in `ls` | on | After login, if the server shows a bash/zsh `$` or `#` prompt and `ls` has no alias yet, CirSSH quietly runs `alias ls='ls --color=auto'`. The command is not shown. |
| Editor | Notepad | Program used to edit server files; **Browse…** to pick e.g. `notepad++.exe` or `Code.exe` |
| Double-click | Edit the file | What double-clicking a file in the Server pane does: edit it, or download it |

**Custom colours:** choose *Colours → Custom…*. It starts from the theme you had; *Start from* copies
another theme. Change any of the 20 colours; the preview shows `ls` and `grep` output. `ls` shows
folders in bright blue, programs in bright green, archives in bright red, links in bright cyan and
images in bright magenta (bold text uses the bright colours). Coloured backgrounds use the basic
colours: e.g. shared folders such as `/tmp` are shown on green.

## Keyboard

| Keys | Action |
|------|--------|
| **Tabs** | |
| `Ctrl+Tab` / `Ctrl+Shift+Tab` | Next / previous tab |
| `Ctrl+Shift+W` | Close tab (middle-click on a tab also closes it) |
| `Enter` in a disconnected tab | Reconnect |
| **Terminal** | |
| `Ctrl+Shift+C` | Copy the selection |
| `Ctrl+Shift+V`, `Shift+Insert`, right-click | Paste |
| `Ctrl+Shift+F` | Find; then `Enter` / `Shift+Enter` (or `F3` / `Shift+F3`) for next / previous, `Esc` to close |
| `Ctrl` + mouse wheel, `Ctrl+=` / `Ctrl+-` / `Ctrl+0` | Bigger / smaller / default font (all tabs) |
| `Ctrl+Shift+Space` | Saved commands menu; type to filter, `↑`/`↓` and `Enter` to send, `Esc` to close |
| `Ctrl+Shift+E` | Show / hide the file panes (same as the **Files** button) |
| `Ctrl+Shift+A` | Show / hide the AI assistant (same as the **AI** button) |
| **AI assistant** | |
| `Enter` / `Shift+Enter` | Send / new line |
| `Esc` | Back to the terminal |
| **File panes** | |
| `Enter` / double-click | Open a folder; on a file: open it (This PC) or edit it (Server; or download, see Settings) |
| `Backspace` | Up one folder |
| `F2` / `Del` / `F5` | Rename / delete / refresh |
| `F4` (Server pane) | Edit the selected file in your editor |
| `Ctrl+A`, `Ctrl`/`Shift` + click, arrow keys | Select |

## Requirements

Windows 10/11 x64. CirSSH uses the Microsoft Edge **WebView2** runtime, which is built in to
Windows 11 and current Windows 10. If it is missing, CirSSH offers to install it.

## Data

Stored in `%APPDATA%\CirSSH\`:

| File | Contents |
|------|----------|
| `sessions.json` | Saved sessions (passwords only as DPAPI-encrypted data) |
| `known_hosts`   | Trusted host keys (OpenSSH format) |
| `settings.json` | Preferences from the Settings dialog |
| `snippets.json` | Saved commands |
| `ai.json`       | AI servers and options (API keys only as DPAPI-encrypted data) |

Claude Code runs in an empty folder, `%LOCALAPPDATA%\CirSSH\claude-work\`, which also holds its
per-conversation tool settings while a conversation is open. Claude Code keeps its own conversation
history in `%USERPROFILE%\.claude\` as usual.

Files opened with **Edit** are copied to `%TEMP%\CirSSH-edit\` while you edit them. Copies older
than 7 days are removed when CirSSH starts.

If a server's key changes for a legitimate reason (e.g. it was reinstalled), delete its line from
`known_hosts`; the error message gives the line number.

## Saved commands

Click **Commands** above the terminal (or press `Ctrl+Shift+Space`) to see your saved commands.
Click one, or pick it with the arrow keys and press `Enter`, to send it to the terminal.

- **＋ New command…** saves a new one. If text is selected in the terminal, it is filled in.
- **Run immediately** (per command): when ticked, Enter is pressed after the command. When not ticked,
  the command is only typed at the prompt so you can change it before pressing Enter yourself.
- **Show for:** *All sessions* (default) or *Only* one saved session; such a command shows only in
  that session's tabs. Deleting the session deletes its commands too.
- A command can have several lines; they are sent as one paste.
- Right-click a command (or click ✎) to edit, duplicate or delete it.

## AI assistant

Click **AI** above the terminal (or press `Ctrl+Shift+A`) to open the assistant next to the terminal.
Describe what to set up or what is wrong (“nginx returns 502”, “the disk is full”, “add a daily
backup of /var/www”). The AI looks around with commands, explains what it finds, and proposes fixes.
Each tab has its own conversation; **⟳** starts a new one.

**Set-up:** Settings → *AI assistant* → **＋ Claude Code (訂閱)**, **＋ Claude API** or **＋ OpenAI-compatible**.

| | Claude Code (subscription) | Claude API | OpenAI-compatible |
|---|---|---|---|
| Needs | Claude Code installed and logged in on this PC | an API key (console.anthropic.com) | a server, e.g. Ollama |
| Server URL | — | leave empty | e.g. `http://ollama-host:11434/v1` (must end in `/v1` for Ollama) |
| Model | empty = Claude Code's default, or `opus` / `sonnet` / `fable` / `haiku` | `claude-opus-5-5` (default) or another Claude model | click **Load models** and pick one |
| API key | — | needed | only if the server asks for one |
| Cost | counts against your subscription's usage limits | billed per token | free (your hardware) |

Click **Test** to check it (for Claude Code it also shows which account is logged in). The first server is the default; switch servers in the panel's header.
For local models, pick one that supports tool calling (e.g. Qwen 3, Llama 3.1+, Mistral).

**What runs by itself, and what waits for you**
- Commands that only look (`ls`, `cat`, `grep`, `df`, `ps`, `systemctl status`, `journalctl`,
  `nginx -t`, `docker ps` …) run at once and their output goes back to the AI. Untick *Run read-only
  commands without asking* in Settings to approve these too.
- Everything else waits: **Run** (after editing the command if you like) or **Skip**, with an optional
  note that is passed to the AI. Commands with `sudo`, redirection, `$( )` or an unknown program
  always wait. Dangerous ones (`rm -r`, `mkfs`, `dd`, `reboot`, flushing the firewall …) are marked
  with a red ⚠.
- **Change file** cards show a diff of the change; **Edit content** lets you change the text first.
  The old file is kept next to it as `name.cirssh-bak-YYYYmmdd-HHMMSS`. Files you can't write are
  written with `sudo`.
- After 40 steps in one request the AI pauses and asks whether to continue. **Stop** ends a request
  at any time (a running command is stopped too).
- When a step waits while the panel is hidden, the panel opens and the **AI** button shows a count.

**Where commands run** (switch in the panel's header; the default is in Settings)

| | 獨立通道 — separate channel (default) | 在 terminal — in the terminal |
|---|---|---|
| How | each command on its own SSH channel, output shown in the panel | typed at your prompt; you see it run |
| Your terminal | left alone; you can keep working | don't type while the AI works |
| `cd`, `sudo -i`, `su`, virtualenvs | don't carry over between commands | carry over, like typing yourself |
| Interactive programs | not possible (no terminal) | possible, but the AI can't answer prompts |
| Works with | any server | bash, zsh, sh at a normal prompt |

**Claude subscription (Claude Code):** install Claude Code from
[claude.com/claude-code](https://claude.com/claude-code) (the native Windows installer puts
`claude.exe` in `%USERPROFILE%\.local\bin`, where CirSSH finds it), run `claude` once in a terminal
and log in with your Claude account, then add **Claude Code (訂閱)** in Settings. CirSSH starts
`claude` in the background, one per tab, with **all of Claude Code's own tools switched off**: it
cannot run anything on your PC. Its only tools are CirSSH's run command / read file / change file,
which go through the same approval cards as above. CirSSH never reads your Claude login; if
Claude Code is logged in with an API key instead of a subscription, **Test** says so. Stop ends the
background `claude`; the next message continues the same conversation.

Gemini and Meta Muse are not supported this way yet: Google moved subscription users from Gemini CLI
to the new Antigravity CLI (June 2026), and Muse Code has no Windows version or background mode yet.
Both can still be used through an OpenAI-compatible API (with a key).

**sudo:** when a command starts with `sudo` and the server wants a password, CirSSH asks you for it.
It is kept in memory for that connection only and is **never sent to the AI**.

**Privacy:** the AI server receives your messages, the output of the commands it runs, files it reads,
and terminal text you attach (tick *Attach terminal*: the selection, or the last 200 lines). Saved
passwords, keys and the sudo password are never sent. With a local Ollama server nothing leaves your
network. API keys are stored encrypted with DPAPI and are never shown again.

## Export and import sessions

- **Export:** click **⋯** next to *Sessions* → **Export all sessions…**; or right-click a folder →
  **Export folder…**; or right-click one session → **Export…**. You choose where to save the `.json` file.
- **Import:** **⋯** → **Import sessions…** and pick an exported file. Sessions already in your list
  (same name, host, port and user) are not added twice; folders are kept.
- **Passwords and passphrases are never exported.** DPAPI ties them to one Windows account on one PC,
  so they could not be read elsewhere anyway. After importing, you are asked for them on first connect.
- Key file paths are exported as they are. If a key file is not found on the new PC, CirSSH tells you
  which sessions need it; edit them to choose the key.

## Build (on Linux, cross-compiled; no cgo or mingw needed)

You need:

- [Go](https://go.dev/dl/) 1.26 or newer
- [Node.js](https://nodejs.org/) 20.19 or newer, with npm
- the Wails CLI v2.17.2: `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`
  (it is installed in `$(go env GOPATH)/bin`, which should be on your `PATH`)

```bash
git clone <this repository's URL> CirSSH
cd CirSSH
./scripts/build-windows.sh        # test + build → build/bin/CirSSH.exe
```

`build-windows.sh` checks that `go`, `npm` and `wails` are found, builds the frontend (running
`npm install` in `frontend/` the first time), then runs `go test ./...`, `GOOS=windows go vet ./...`
and `wails build -platform windows/amd64`.

On Windows, `wails build -clean -trimpath -ldflags "-s -w"` in the project folder should do the same
(not tested yet).

- `frontend/.npmrc` sets `legacy-peer-deps` because Vite 8's optional devtools peers conflict.
- After changing Go methods used by the UI, run `wails generate module` to refresh `frontend/wailsjs/`.
- Type-check the UI with `cd frontend && npx svelte-check`.
- See [build/README.md](build/README.md) for the icon, version information and an installer.

## Layout

```
main.go, app.go          Wails entry point; App methods called from the UI
internal/sshconn         dial, auth chain, known_hosts, .ppk/OpenSSH key loading
internal/terminal        PTY shell session
internal/transfer        SFTP browsing + upload/download queue
internal/edit            "Edit": download to temp, open the editor, upload on every save
internal/localfs         local file listing (drives on Windows)
internal/forward         -L / -R port forwarding
internal/store           sessions.json, snippets.json (saved commands), export / import
internal/settings        settings.json
internal/ai              AI assistant: Claude (anthropic-sdk-go), Claude Code (background CLI + a small
                         MCP tool server on 127.0.0.1) and OpenAI-compatible providers, the agent loop,
                         command classifier, command runners (channel / terminal), file read/write
internal/secret          DPAPI encryption
internal/testsrv         in-process SSH/SFTP server used by the tests
frontend/src             Svelte 5 + TypeScript UI
  App.svelte             window layout, tabs, Explorer drop, prompts
  components/            Sidebar, TabView (terminal + search), AIPanel, SnippetMenu, FilePane, TransferList, dialogs
  lib/ai.svelte.ts       AI conversation state per tab
  lib/state.svelte.ts    shared UI state (sessions, tabs, settings, toasts)
  lib/themes.ts          terminal colour themes
scripts/                 build-windows.sh, make-icon.py
build/                   icon, Windows manifest/version info, output in build/bin
```

## Tests

`go test ./...` runs end-to-end tests against an in-process SSH/SFTP server. It needs the built
frontend (`frontend/dist`), so on a fresh clone run `./scripts/build-windows.sh` once, or
`cd frontend && npm install && npm run build`.

- login with password, keys and `.ppk` files (with passphrases); host key accept / reject / changed
- folder upload and download compared byte for byte; overwrite / skip; cancel
- `-L` port forwarding round trip
- Edit: upload on save, keeps permissions, asks when the server copy changed, refuses folders and
  large files, cleans old temp copies
- sessions and settings files: save, reload, validation (a session needs a name and a host)
- saved commands: tidied and named on save, bound to a session or to all, removed with their session
- session export / import: no passwords or IDs in the file, duplicates not re-added, bad entries
  skipped, missing key files reported, files from other programs or newer versions refused
- the App as the UI uses it: connect, remember the password, upload, edit, disconnect, cancel a login
- AI: the read-only / needs-approval / dangerous classifier; commands on a channel (exit codes,
  timeout, stop, output limits, sudo with and without a password) and in the terminal (output
  between markers); file read / write with backup, diff and sudo; the agent loop with a scripted
  model (auto-run, approval, skip, edited commands, stop, the 40-step pause); Claude and OpenAI
  requests replayed against a local test server; API keys encrypted and never returned to the UI
- Claude Code: a fake `claude` (the test binary itself) speaks stream-json and calls the tools over
  MCP: built-in tools switched off, automatic and approved commands on the SSH server, skip with a
  note, parallel calls, Stop then resume, login errors, too-old versions; the MCP server refuses
  missing or wrong tokens

## Known limitations

- Not yet tried on a real Windows PC: DPAPI password storage, the drive list, dropping files from
  Explorer, starting the editor, `Ctrl+Shift+Space`, `Ctrl+Shift+A`, and `Ctrl` + mouse wheel inside WebView2.
- The Server pane does not follow the terminal's current folder; go to the folder in the pane yourself.
- Only Linux/Unix servers have been tested; Windows OpenSSH servers have not.
- The `ls` colour step only works with bash and zsh; other shells (and network devices) are left alone.
  On servers where `HISTCONTROL` does not ignore commands starting with a space, the alias line is
  kept in the shell history.
- The AI assistant has only been tested against recorded and simulated AI servers (and a simulated
  Claude Code), not yet with a live Claude key, a real Claude Code on Windows or a real Ollama server.
- Claude Code installed with npm (`claude.cmd`) should work (untested), but Stop may leave its node process running;
  use the native installer (`claude.exe`). Small local models often handle tool calls poorly.
- The read-only check is cautious but not perfect: read the command before you click **Run**.
- Saved passwords stay on the PC where they were saved; exported session files don't include them.

## Developer and contact

| | |
|---|---|
| Developer | Cirtron Technology Development Ltd. |
| Email | [info@cirtron.com](mailto:info@cirtron.com) |
| Website | [https://www.cirtron.com](https://www.cirtron.com) |

## Licence

Proprietary software. Copyright © 2026 Cirtron Technology Development Ltd. All rights reserved.
Copying, changing or distributing it without written permission is not allowed.

CirSSH uses open-source components that keep their own licences, among them Wails,
golang.org/x/crypto, pkg/sftp, anthropic-sdk-go, xterm.js and Svelte. Their licence files are in the
Go module cache (`go mod download`) and in `frontend/node_modules` after `npm install`.
