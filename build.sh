#!/bin/sh
# Builds dist/windows-drivers.exe (a single native Windows executable) from any OS
# with Go installed. Tests run first; the icon and manifest are embedded.
set -eu
cd "$(dirname "$0")"

GO="${GO:-go}"
VERSION="${VERSION:-1.1.0}"

echo "==> tests"
"$GO" test ./...

echo "==> icon"
"$GO" run ./tools/genicon assets/icon.ico

echo "==> resources (manifest + icon)"
RSRC="${RSRC:-}"
if [ -z "$RSRC" ]; then
  if command -v rsrc >/dev/null 2>&1; then
    RSRC="$(command -v rsrc)"
  else
    RSRC="$("$GO" env GOPATH)/bin/rsrc"
  fi
fi
if [ ! -x "$RSRC" ]; then
  echo "rsrc not found; installing github.com/akavel/rsrc@v0.10.2"
  "$GO" install github.com/akavel/rsrc@v0.10.2
  RSRC="$("$GO" env GOPATH)/bin/rsrc"
fi
"$RSRC" -manifest assets/windows-drivers.manifest -ico assets/icon.ico -arch amd64 -o cmd/windows-drivers/rsrc.syso

echo "==> windows/amd64 binary"
mkdir -p dist
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 "$GO" build \
  -trimpath \
  -ldflags "-H windowsgui -s -w -X github.com/DaniFdz/windows-drivers/internal/version.Version=${VERSION}" \
  -o dist/windows-drivers.exe ./cmd/windows-drivers

echo "==> built dist/windows-drivers.exe"
ls -l dist/windows-drivers.exe
