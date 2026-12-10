#!/usr/bin/env bash
set -euo pipefail

tag="${1:?Usage: publish-release.sh <release-tag>}"
cd dist

# Keep these names in sync with .goreleaser.yml and the installers.
archives=(balde_{Linux,Darwin}_{x86_64,arm64}.tar.gz balde_Windows_{x86_64,arm64}.zip)
for archive in "${archives[@]}"; do
  if [[ ! -f "$archive" ]]; then
    echo "Missing release archive: $archive" >&2
    exit 1
  fi
done
sha256sum --check --strict checksums.txt

if [[ "$(gh release view "$tag" --json isDraft --jq '.isDraft')" != true ]]; then
  echo "Refusing to upload: $tag is not an existing draft release" >&2
  exit 1
fi

# A retry can replace partially uploaded assets on the draft.
gh release upload "$tag" "${archives[@]}" checksums.txt --clobber
gh release edit "$tag" --draft=false --verify-tag
