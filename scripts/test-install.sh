#!/bin/sh
# Exercise checksum failure and packed mirror installation without contacting GitHub.
set -eu
repo=$(cd "$(dirname "$0")/.." && pwd)
scratch=$(mktemp -d)
trap 'rm -rf "$scratch"' EXIT
mkdir -p "$scratch/fixtures" "$scratch/bin"
export fixtures="$scratch/fixtures"
cat > "$scratch/bin/curl" <<'CURL'
#!/bin/sh
set -eu
# The installer writes curl output to stdout.
for arg do url=$arg; done
cat "$fixtures/${url##*/}"
CURL
chmod +x "$scratch/bin/curl"
export PATH="$scratch/bin:$PATH"
un=$(uname -s | tr '[:upper:]' '[:lower:]')
case $(uname -m) in aarch64|arm64) arch=arm64;; x86_64) arch=amd64;; *) exit 1;; esac
name="terraform-provider-autohand_0.1.0_${un}_${arch}.zip"
sums="$fixtures/terraform-provider-autohand_0.1.0_SHA256SUMS"
echo package > "$fixtures/$name"
(cd "$fixtures" && shasum -a 256 "$name") > "$sums"
sh "$repo/scripts/install-provider.sh" 0.1.0 "$scratch/mirror"
installed="$scratch/mirror/registry.terraform.io/autohandai/autohand/$name"
cmp "$fixtures/$name" "$installed"
echo damaged > "$fixtures/$name"
if sh "$repo/scripts/install-provider.sh" 0.1.0 "$scratch/mirror"; then exit 1; fi
test "$(cat "$installed")" = package
if sh "$repo/scripts/install-provider.sh" '../bad' "$scratch/mirror"; then exit 1; fi
