#!/usr/bin/env bash
# Verify an already trusted release bundle. By default load into an isolated daemon.
set -euo pipefail

integrity_only=false
if [[ "${1:-}" = --integrity-only ]]; then
  integrity_only=true
  shift
fi
if [[ $# != 2 || ! "$2" =~ ^[0-9a-f]{40}$ ]]; then
  echo 'usage: verify-release-images.sh [--integrity-only] <bundle-directory> <expected-commit-sha>' >&2
  exit 2
fi

export LC_ALL=C
commit=$2
cd -- "$1"

for file in images.tar.gz manifest.txt SHA256SUMS; do
  if [[ ! -f "$file" || -L "$file" ]]; then
    echo 'Verification requires regular bundle files, not paths to another file or device.' >&2
    exit 1
  fi
done

verify_manifest() {
  local key value role seen='|' count=0
  while IFS='=' read -r key value || [[ -n "$key" || -n "$value" ]]; do
    [[ "$key" =~ ^[a-z_]+$ && -n "$value" && "$seen" != *"|$key|"* ]] || return 1
    case "$key" in
      commit) [[ "$value" = "$commit" ]] || return 1 ;;
      public_api_base) [[ "$value" = /api/v1 ]] || return 1 ;;
      api_image|web_image|migrate_image)
        role=${key%_image}
        [[ "$value" = "anime-intelligence/$role:$commit" ]] || return 1
        ;;
      api_image_id|web_image_id|migrate_image_id)
        [[ "$value" =~ ^sha256:[0-9a-f]{64}$ ]] || return 1
        ;;
      *) return 1 ;;
    esac
    seen+="$key|"
    count=$((count + 1))
  done < manifest.txt
  [[ "$count" = 8 ]]
}

bundle_sums() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum images.tar.gz manifest.txt
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 images.tar.gz manifest.txt
  else
    echo 'Install sha256sum or shasum to verify release bundle checksums.' >&2
    return 1
  fi
}

if ! bundle_sums | cmp -s - SHA256SUMS; then
  echo 'Release bundle checksums do not match.' >&2
  exit 1
fi
if ! verify_manifest; then
  echo 'Release manifest does not match the expected commit and images.' >&2
  exit 1
fi
if "$integrity_only"; then
  echo 'Release bundle files and manifest match the expected commit; images were not loaded or inspected.'
  exit 0
fi
if ! command -v docker >/dev/null 2>&1; then
  echo 'Full release bundle verification requires an isolated Docker daemon.' >&2
  exit 1
fi

for role in api web migrate; do
  if docker image inspect "anime-intelligence/$role:$commit" >/dev/null 2>&1; then
    echo 'Expected image tags must be absent before archive verification.' >&2
    exit 1
  fi
done

docker image load --input images.tar.gz
for role in api web migrate; do
  image="anime-intelligence/$role:$commit"
  id=$(docker image inspect --format '{{.Id}}' "$image")
  revision=$(docker image inspect --format '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$image")
  if [[ "$revision" != "$commit" ]] || ! grep -Fqx "${role}_image_id=$id" manifest.txt; then
    echo "Loaded $role image does not match the reviewed manifest." >&2
    exit 1
  fi
done
