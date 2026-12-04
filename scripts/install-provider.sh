#!/bin/sh
# Install a released archive in a Terraform packed filesystem mirror.
set -eu
valid_version() {
  case "$1" in ''|*[!0-9.]*) return 1;; esac
  printf '%s\n' "$1" | LC_ALL=C grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'
}
if [ "$#" -lt 1 ] || [ "$#" -gt 2 ] || ! valid_version "$1"; then
  echo 'Usage: sh install-provider.sh MAJOR.MINOR.PATCH [MIRROR_DIRECTORY]' >&2
  exit 2
fi
version=$1
mirror=${2:-"$HOME/.terraform.d/plugins"}
case $(uname -s) in Darwin) os=darwin;; Linux) os=linux;; *) echo 'This installer supports macOS and Linux.' >&2; exit 2;; esac
case $(uname -m) in arm64|aarch64) arch=arm64;; x86_64|amd64) arch=amd64;; *) echo 'Unsupported architecture.' >&2; exit 2;; esac
name="terraform-provider-autohand_${version}_${os}_${arch}.zip"
manifest="terraform-provider-autohand_${version}_SHA256SUMS"
release="https://github.com/autohandai/autohand-code-provider/releases/download/v$version"
destination="$mirror/registry.terraform.io/autohandai/autohand"
mkdir -p "$destination"
stage=$(mktemp -d "$destination/.install.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
trap 'exit 1' HUP INT TERM
curl -fsSL --retry 3 --proto '=https' --proto-redir '=https' "$release/$name" > "$stage/$name"
curl -fsSL --retry 3 --proto '=https' --proto-redir '=https' "$release/$manifest" > "$stage/$manifest"
expected=$(awk -v target="$name" '$2 == target {print $1}' "$stage/$manifest")
if command -v sha256sum >/dev/null 2>&1; then
  line=$(sha256sum < "$stage/$name")
else
  line=$(shasum -a 256 < "$stage/$name")
fi
actual=${line%% *}
if [ "${#actual}" != 64 ] || [ "$expected" != "$actual" ]; then
  echo "SHA-256 verification failed for $name" >&2
  exit 1
fi
mv -f "$stage/$name" "$destination/$name"
printf 'Installed %s\n' "$destination/$name"
