#!/usr/bin/env bash
# Build build/bin/CirSSH.exe (Windows x64) from Linux. No cgo/mingw needed.
# Requirements: Go >= 1.26, Node.js >= 20.19 with npm,
#               Wails CLI v2.17.2 (go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2)
# It builds the frontend first (main.go embeds frontend/dist, so the Go tests need it).
set -euo pipefail
cd "$(dirname "$0")/.."

# Common install locations that may not be on PATH yet.
for d in "$HOME/sdk/go/bin" "/usr/local/go/bin" "$HOME/go/bin"; do
  [ -d "$d" ] && PATH="$d:$PATH"
done
if command -v go >/dev/null; then PATH="$(go env GOPATH)/bin:$PATH"; fi
export PATH

missing=0
for c in go npm wails; do
  if ! command -v "$c" >/dev/null; then echo "build-windows.sh: '$c' not found on PATH" >&2; missing=1; fi
done
if [ "$missing" = 1 ]; then
  echo "Install Go (https://go.dev/dl/), Node.js (https://nodejs.org/) and the Wails CLI:" >&2
  echo "  go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2" >&2
  exit 1
fi

# Frontend: install the packages on the first run (or after package.json changed), then build.
(
  cd frontend
  if [ ! -d node_modules ] || [ package.json -nt node_modules ] || [ package-lock.json -nt node_modules ]; then
    npm install
  fi
  npm run build
)

go test ./...
GOOS=windows go vet ./...
# -s: the frontend was built above
wails build -platform windows/amd64 -clean -s -trimpath -ldflags "-s -w" -o CirSSH.exe "$@"
ls -l build/bin/CirSSH.exe
