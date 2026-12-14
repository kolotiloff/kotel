#!/usr/bin/env bash
# Prepare a private candidate for a regular installed client. No publication,
# no pilot launchers and no changes to the running client or its update feed.
set -euo pipefail
umask 077
if [[ "$(uname -s)" != Darwin || $# != 5 ]]; then
  echo "Usage on Mac: $0 TARGET VERSION BUILD NOTES_FILE NEW_OUTPUT_DIRECTORY" >&2
  exit 1
fi
target=$1 version=$2 number=$3 notes=$4 out=$5
case "$target" in
  windows-amd64|windows-arm64|linux-amd64|linux-arm64|darwin-arm64) ;;
  *) echo "Unsupported platform: $target" >&2; exit 1 ;;
esac
[[ "$out" == /* && -f "$notes" && -s "$notes" ]] || { echo 'Use an absolute output path and nonempty notes.' >&2; exit 1; }
[[ "$notes" == /* ]] || notes="$PWD/$notes"
cd "$(git rev-parse --show-toplevel)"
revision="$(git rev-parse HEAD)"
python3 scripts/release_version.py --build-number "$version" "$number" >/dev/null
mkdir "$out"
cp "$notes" "$out/notes.txt"
mkdir "$out/source"
git archive "$revision" | tar -x -C "$out/source"
cd "$out/source"
key="$(cat desktop/macos/update-public-key.txt)"
cli="${KOTEL_CLI:-$HOME/Applications/Kotel.app/Contents/Resources/kotel}"
installed="$("$cli" version)"
python3 - "$installed" "$number" <<'PYTHON'
import json, sys
sender = json.loads(sys.argv[1])
if not 0 < sender.get('build', 0) < int(sys.argv[2]):
    raise SystemExit('Build number must exceed the installed sender build.')
PYTHON
sdk="${SPARKLE_DIR:-$out/sparkle-sdk}"
bash scripts/fetch-sparkle.sh "$sdk"
[[ "$("$sdk/bin/generate_keys" --account agent-messenger-preview -p)" == "$key" ]] || {
  echo 'Local signer does not match the installed distribution.' >&2; exit 1
}
if [[ "$target" == darwin-* ]]; then
  KOTEL_LOCAL_DESKTOP_PREVIEW=0 SPARKLE_DIR="$sdk" bash scripts/build-mac-app.sh "$out/mac" "$version" "$revision" "$number"
  python3 scripts/publish-local-update.py "$out/mac" --sparkle "$sdk" --notes "$out/notes.txt" --directory "$out/stage"
  assets="$out/mac/release-assets"
else
  bash scripts/package-others.sh "$version" "$revision" "$out/bin" "$out/archives" "$number"
  assets="$out/signed"
  python3 scripts/sign-other-updates.py "$out/archives" --version "$version" --build "$number" \
    --revision "$revision" --notes "$out/notes.txt" --public-key "$key" --sparkle "$sdk" --target "$target" --out "$assets"
fi
# Verify the sender can read this package without changing its real cache.
mkdir "$out/verification"
HOME="$out/verification" "$cli" update-cache "$target" "$assets"
printf 'Verified %s (%s) from %s. Cache on the regular sender with:\n' "$version" "$number" "$revision"
printf '%q update-cache %q %q\n' "$cli" "$target" "$assets"
