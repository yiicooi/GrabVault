#!/bin/bash
set -euo pipefail

if [[ $(uname -s) != Darwin ]]; then
  echo 'macOS packaging requires a Mac.' >&2
  exit 1
fi
if [[ $# -gt 1 ]]; then
  echo 'Usage: scripts/build-macos.sh [arm64|amd64]' >&2
  exit 1
fi
target_arch=${1:-$(go env GOHOSTARCH)}
case "$target_arch" in
  arm64) native_arch=arm64 ;;
  amd64) native_arch=x86_64 ;;
  *) echo 'Supported macOS architectures: arm64, amd64.' >&2; exit 1 ;;
esac

cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.."
version=$(python3 - <<'PY'
import json
import re
with open('mygo.json', encoding='utf-8') as source:
    version = json.load(source)['version']
if not re.fullmatch(r'\d+\.\d+\.\d+', version):
    raise SystemExit('macOS builds require a stable version in mygo.json')
print(version)
PY
)

go test ./...
go test -race ./...
go tool mygo vet
# Vision uses synthetic fixtures and needs neither screen access nor a UI.
# Focus-sensitive native window tests stay in the local desktop suite.
go test -tags integration ./internal/ocr -run '^TestMacVision' -count=1 -v -timeout 120s

go tool mygo build -platform "darwin/$target_arch"
app="dist/darwin-$target_arch/GrabVault.app"
codesign --verify --deep --strict --verbose=2 "$app"
lipo "$app/Contents/MacOS/GrabVault" -verify_arch "$native_arch"
lipo "$app/Contents/Resources/libSqlitecore.dylib" -verify_arch "$native_arch"

# Check the packaged helper's entry point before distributing the app.
if [[ $(go env GOHOSTARCH) == "$target_arch" ]]; then
  report_dir="build/macos-$target_arch"
  mkdir -p "$report_dir"
  "$app/Contents/MacOS/GrabVault" --grabvault-ocr < internal/ocr/testdata/light.png > "$report_dir/ocr-smoke.json"
  python3 - "$report_dir/ocr-smoke.json" <<'PY'
import json
import sys
with open(sys.argv[1], encoding='utf-8') as source:
    result = json.load(source)
for expected in ('截图文字识别', 'GrabVault 2026', 'English 123'):
    if expected not in result.get('text', ''):
        raise SystemExit('Packaged Vision OCR smoke test failed')
print('Packaged Vision OCR smoke test passed')
PY
fi

downloads="dist/macos-release-$target_arch"
mkdir -p "$downloads"
cp "dist/darwin-$target_arch/grabvault-$version-$target_arch.dmg" "$downloads/GrabVault-macOS-$target_arch.dmg"
(
  cd "$downloads"
  shasum -a 256 "GrabVault-macOS-$target_arch.dmg" > "SHA256SUMS-macos-$target_arch.txt"
)
echo "macOS downloads: $downloads"
