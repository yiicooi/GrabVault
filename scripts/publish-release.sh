#!/bin/bash
set -euo pipefail

if [[ $# != 3 ]]; then
  echo 'Usage: publish-release.sh <assets-directory> <tag> <commit>' >&2
  exit 1
fi
: "${GH_REPO:?GH_REPO must name the release repository}"
assets_directory=$1
release_tag=$2
release_commit=$3
project_root=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
expected_tag=$(python3 - "$project_root/mygo.json" <<'PY'
import json, sys
with open(sys.argv[1], encoding='utf-8') as source:
    print('v' + json.load(source)['version'])
PY
)
if [[ "$release_tag" != "$expected_tag" ]]; then
  echo 'Release tag does not match mygo.json.' >&2
  exit 1
fi
notes="$project_root/docs/releases/$release_tag.md"
[[ -s "$notes" ]] || { echo "Release notes missing: $notes" >&2; exit 1; }

assets=(
  GrabVault-Setup-x64.exe
  GrabVault-Portable-x64.zip
  SHA256SUMS.txt
  GrabVault-macOS-arm64.dmg
  SHA256SUMS-macos-arm64.txt
  GrabVault-macOS-amd64.dmg
  SHA256SUMS-macos-amd64.txt
)
cd -- "$assets_directory"
# Validate every platform before creating a draft or changing a release.
for asset in "${assets[@]}"; do
  [[ -s "$asset" ]] || { echo "Release asset missing or empty: $asset" >&2; exit 1; }
done
python3 - <<'PY'
from pathlib import Path
expected = {
    'SHA256SUMS.txt': {'GrabVault-Setup-x64.exe', 'GrabVault-Portable-x64.zip'},
    'SHA256SUMS-macos-arm64.txt': {'GrabVault-macOS-arm64.dmg'},
    'SHA256SUMS-macos-amd64.txt': {'GrabVault-macOS-amd64.dmg'},
}
for manifest, names in expected.items():
    entries = [line.split(maxsplit=1)[1].lstrip('*') for line in Path(manifest).read_text().splitlines() if line.strip()]
    if set(entries) != names or len(entries) != len(names):
        raise SystemExit('Checksum manifest does not cover exactly the expected downloads: ' + manifest)
PY
shasum -a 256 -c SHA256SUMS.txt
shasum -a 256 -c SHA256SUMS-macos-arm64.txt
shasum -a 256 -c SHA256SUMS-macos-amd64.txt

metadata_directory=$(mktemp -d)
trap 'rm -rf -- "$metadata_directory"' EXIT
if gh release view "$release_tag" --repo "$GH_REPO" --json isDraft,targetCommitish > "$metadata_directory/release.json"; then
  python3 - "$metadata_directory/release.json" "$release_commit" <<'PY'
import json, sys
with open(sys.argv[1], encoding='utf-8') as source:
    release = json.load(source)
if not release['isDraft']:
    raise SystemExit('This version is already published; increment the version.')
if release['targetCommitish'] != sys.argv[2]:
    raise SystemExit('The existing draft belongs to a different source commit.')
PY
else
  gh release create "$release_tag" --repo "$GH_REPO" --target "$release_commit" --title "GrabVault $release_tag" --notes-file "$notes" --draft
fi
gh release upload "$release_tag" "${assets[@]}" --repo "$GH_REPO" --clobber
gh release edit "$release_tag" --repo "$GH_REPO" --draft=false --latest
