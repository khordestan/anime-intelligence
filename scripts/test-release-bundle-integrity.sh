#!/usr/bin/env bash
# Synthetic bundle files only. No Docker daemon or registry is needed.
set -euo pipefail

repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
scratch=$(mktemp -d)
trap 'rm -rf -- "$scratch"' EXIT
base=$scratch/base
minimal=$scratch/bin
mkdir "$base" "$minimal"
commit=0123456789abcdef0123456789abcdef01234567
other=fedcba9876543210fedcba9876543210fedcba98
image_id=sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
shell=$BASH
test -x "$shell"
for tool in cmp shasum; do
  ln -s "$(command -v "$tool")" "$minimal/$tool"
done
cat > "$minimal/docker" <<'STUB'
#!/bin/sh
: > "$TEST_DOCKER_MARKER"
exit 99
STUB
chmod +x "$minimal/docker"
export TEST_DOCKER_MARKER="$scratch/docker-called"

printf 'synthetic archive bytes, never loaded\n' > "$base/images.tar.gz"
cat > "$base/manifest.txt" <<MANIFEST
commit=$commit
api_image=anime-intelligence/api:$commit
api_image_id=$image_id
web_image=anime-intelligence/web:$commit
web_image_id=$image_id
migrate_image=anime-intelligence/migrate:$commit
migrate_image_id=$image_id
public_api_base=/api/v1
MANIFEST

checksum() {
  (cd -- "$1" && shasum -a 256 images.tar.gz manifest.txt > SHA256SUMS)
}
checksum "$base"
verify() {
  # Only the portable checksum tool is visible; reaching Docker is a test
  # failure regardless of whether a real daemon happens to be installed.
  PATH="$minimal" "$shell" "$repo/scripts/verify-release-images.sh" "$@"
}
must_fail() {
  local expected=$1
  shift
  if verify "$@" >"$scratch/rejected" 2>&1 || ! grep -Fq "$expected" "$scratch/rejected"; then
    echo "expected verifier rejection: $expected" >&2
    cat "$scratch/rejected" >&2
    exit 1
  fi
}
verify --integrity-only "$base" "$commit" > "$scratch/accepted"
grep -Fxq 'Release bundle files and manifest match the expected commit; images were not loaded or inspected.' "$scratch/accepted"
PATH="$minimal:$PATH" "$shell" "$repo/scripts/verify-release-images.sh" --integrity-only "$base" "$commit" > "$scratch/accepted-native"
cmp -s "$scratch/accepted" "$scratch/accepted-native"
test ! -e "$TEST_DOCKER_MARKER"
must_fail 'manifest does not match' --integrity-only "$base" "$other"

cp -R "$base" "$scratch/archive"
printf 'changed archive\n' >> "$scratch/archive/images.tar.gz"
must_fail 'checksums do not match' --integrity-only "$scratch/archive" "$commit"

cp -R "$base" "$scratch/unhashed"
printf 'unhashed change\n' >> "$scratch/unhashed/manifest.txt"
must_fail 'checksums do not match' --integrity-only "$scratch/unhashed" "$commit"

cp -R "$base" "$scratch/duplicate"
printf 'commit=%s\n' "$commit" >> "$scratch/duplicate/manifest.txt"
checksum "$scratch/duplicate"
must_fail 'manifest does not match' --integrity-only "$scratch/duplicate" "$commit"

cp -R "$base" "$scratch/missing"
sed '$d' "$base/manifest.txt" > "$scratch/missing/manifest.txt"
checksum "$scratch/missing"
must_fail 'manifest does not match' --integrity-only "$scratch/missing" "$commit"

cp -R "$base" "$scratch/wrong-api"
sed 's,public_api_base=/api/v1,public_api_base=/wrong-api,' "$base/manifest.txt" > "$scratch/wrong-api/manifest.txt"
checksum "$scratch/wrong-api"
must_fail 'manifest does not match' --integrity-only "$scratch/wrong-api" "$commit"

cp -R "$base" "$scratch/wrong-image"
sed 's,anime-intelligence/web:,unreviewed/web:,' "$base/manifest.txt" > "$scratch/wrong-image/manifest.txt"
checksum "$scratch/wrong-image"
must_fail 'manifest does not match' --integrity-only "$scratch/wrong-image" "$commit"
must_fail 'manifest does not match' "$scratch/wrong-image" "$commit"

cp -R "$base" "$scratch/bad-id"
sed 's,^api_image_id=.*,api_image_id=sha256:not-a-digest,' "$base/manifest.txt" > "$scratch/bad-id/manifest.txt"
checksum "$scratch/bad-id"
must_fail 'manifest does not match' --integrity-only "$scratch/bad-id" "$commit"

cp -R "$base" "$scratch/unknown"
sed 's,^api_image_id=,other_image_id=,' "$base/manifest.txt" > "$scratch/unknown/manifest.txt"
checksum "$scratch/unknown"
must_fail 'manifest does not match' --integrity-only "$scratch/unknown" "$commit"

cp -R "$base" "$scratch/link"
rm "$scratch/link/images.tar.gz"
ln -s "$base/images.tar.gz" "$scratch/link/images.tar.gz"
must_fail 'requires regular bundle files' --integrity-only "$scratch/link" "$commit"

cp -R "$base" "$scratch/fifo"
rm "$scratch/fifo/images.tar.gz"
mkfifo "$scratch/fifo/images.tar.gz"
must_fail 'requires regular bundle files' --integrity-only "$scratch/fifo" "$commit"

test ! -e "$TEST_DOCKER_MARKER"
printf 'Read-only release bundle integrity verified with Bash %s and shasum; malformed, altered and non-regular inputs rejected before Docker.\n' "$BASH_VERSION"
