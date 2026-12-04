#!/bin/sh
# Cross-compile the tagged source and emit Terraform packed-mirror archives.
set -eu
export TZ=UTC LC_ALL=C
umask 022
if [ "$#" != 2 ]; then
  echo 'Usage: sh scripts/package-release.sh MAJOR.MINOR.PATCH EMPTY_OUTPUT_DIRECTORY' >&2
  exit 2
fi
version=$1
case "$version" in ''|*[!0-9.]*) echo 'Invalid release version' >&2; exit 2;; esac
printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$' || exit 2
mkdir -p "$2"
output=$(cd "$2" && pwd)
if [ -n "$(ls -A "$output")" ]; then
  echo 'Release directory must be empty.' >&2
  exit 1
fi
repo=$(cd "$(dirname "$0")/.." && pwd)
cd "$repo"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM
cp LICENSE "$work/LICENSE"
touch -t 198001020000 "$work/LICENSE"
for os in darwin linux windows; do
  for arch in amd64 arm64; do
    binary="terraform-provider-autohand_v$version"
    if [ "$os" = windows ]; then binary="$binary.exe"; fi
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -buildvcs=false -trimpath -ldflags "-s -w -X main.version=$version" -o "$work/$binary" .
    touch -t 198001020000 "$work/$binary"
    archive="terraform-provider-autohand_${version}_${os}_${arch}.zip"
    (cd "$work" && zip -q -X "$output/$archive" "$binary" LICENSE)
  done
done
cd "$output"
if command -v sha256sum >/dev/null 2>&1; then
  sha256sum terraform-provider-autohand_*.zip > "terraform-provider-autohand_${version}_SHA256SUMS"
else
  shasum -a 256 terraform-provider-autohand_*.zip > "terraform-provider-autohand_${version}_SHA256SUMS"
fi
