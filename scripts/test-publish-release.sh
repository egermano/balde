#!/usr/bin/env bash
set -euo pipefail

publish="$(cd "$(dirname "$0")" && pwd)/publish-release.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cd "$tmp"

cat > gh <<'EOF'
#!/usr/bin/env bash
set -eu
[[ "$1" == release && "$3" == v0.1.0-alpha.6 ]]
echo "$2" >> "$CALLS"
case "$2" in
  view) echo "${IS_DRAFT:-true}" ;;
  upload) [[ "$#" == 11 && "${FAIL_UPLOAD:-0}" == 0 ]] ;;
  edit) [[ "$*" == 'release edit v0.1.0-alpha.6 --draft=false --verify-tag' ]] ;;
  *) exit 1 ;;
esac
EOF
chmod +x gh
export PATH="$tmp:$PATH"
export CALLS="$tmp/calls"

mkdir dist
touch dist/balde_{Linux,Darwin}_{x86_64,arm64}.tar.gz \
      dist/balde_Windows_{x86_64,arm64}.zip
(cd dist && sha256sum balde_* > checksums.txt)

if FAIL_UPLOAD=1 bash "$publish" v0.1.0-alpha.6; then
  echo "Expected upload failure" >&2
  exit 1
fi
[[ "$(cat calls)" == $'view\nupload' ]]

: > calls
bash "$publish" v0.1.0-alpha.6
[[ "$(cat calls)" == $'view\nupload\nedit' ]]

: > calls
if IS_DRAFT=false bash "$publish" v0.1.0-alpha.6; then
  echo "Expected published release to be rejected" >&2
  exit 1
fi
[[ "$(cat calls)" == view ]]

: > calls
echo "corrupt" >> dist/balde_Linux_x86_64.tar.gz
if bash "$publish" v0.1.0-alpha.6; then
  echo "Expected checksum failure" >&2
  exit 1
fi
[[ ! -s calls ]]

echo "Release publishing tests passed"
